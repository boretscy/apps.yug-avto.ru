package cis

import (
	"context"
	"encoding/json"
	"log"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/jmoiron/sqlx"
)

const (
	searchLogBufferSize = 1024
	searchLogBatchSize  = 50
	searchLogFlushEvery = 2 * time.Second
	searchLogMaxLen     = 255
)

var (
	reEmail = regexp.MustCompile(`(?i)[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}`)
	// Phone numbers: +7 / 8 / 7 followed by 10 digits with optional separators (spaces, dashes, parens)
	rePhone = regexp.MustCompile(`(?:(?:\+|8|7)[\s\-\(\)]*)?(?:\d[\s\-\(\)]*){10,11}`)
	// 17-char VIN (excluding I, O, Q per ISO 3779, case-insensitive)
	reVIN = regexp.MustCompile(`(?i)\b[a-hj-npr-z0-9]{17}\b`)
	// Scanner / exploit probe patterns (SQLi, XSS) filtered out of search telemetry
	reScannerSQLi = regexp.MustCompile(`(?i)(?:\bsleep\s*\(|\bwaitfor\b|\bunion\s+select\b|\b(?:and|or)\s+\d+\s*=\s*\d+|--\s+-|/\*|\*/|;\s*(?:drop|select|insert|delete|update)\b)`)
	reScannerXSS = regexp.MustCompile(`(?i)(?:<\s*/?\s*(?:script|b|img|svg|iframe|body|input|a|div)\b|javascript:|onerror\s*=|onload\s*=|alert\s*\()`)
	reScannerQuoteJunk = regexp.MustCompile(`['"<>]{2,}|['"][a-zA-Z0-9_]*[<>()]`)
)

// IsScannerNoise reports whether a query looks like an automated SQLi/XSS probe.
func IsScannerNoise(s string) bool {
	if s == "" {
		return false
	}
	return reScannerSQLi.MatchString(s) || reScannerXSS.MatchString(s) || reScannerQuoteJunk.MatchString(s)
}

// SearchLogEntry represents one anonymized search telemetry record.
type SearchLogEntry struct {
	Env              string
	QueryRaw         string
	QueryNorm        string
	ParsedFilterJSON []byte
	CountsNew        int
	CountsUsed       int
	IsZeroResult     bool
	LatencyMs        int64
	ModelMode        string
	ShadowDiffJSON   []byte
}

// SearchLogger asynchronously batches and writes anonymized search logs to MySQL.
type SearchLogger struct {
	db      *sqlx.DB
	env     string
	ch      chan SearchLogEntry
	wg      sync.WaitGroup
	dropped atomic.Uint64
	errors  atomic.Uint64
	once    sync.Once
}

// NewSearchLogger creates and starts an async search logger.
func NewSearchLogger(db *sqlx.DB, env string) *SearchLogger {
	if env != "dev" {
		env = "prod"
	}
	sl := &SearchLogger{
		db:  db,
		env: env,
		ch:  make(chan SearchLogEntry, searchLogBufferSize),
	}
	sl.wg.Add(1)
	go sl.run()
	return sl
}

// MaskPII masks phones, emails, and 17-char VINs before truncation.
func MaskPII(s string) string {
	if s == "" {
		return ""
	}
	s = reEmail.ReplaceAllString(s, "[EMAIL]")
	s = reVIN.ReplaceAllString(s, "[VIN]")
	s = rePhone.ReplaceAllStringFunc(s, func(match string) string {
		digits := 0
		for _, r := range match {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		// Avoid masking short numbers like prices or years; only 10-11 digit phone-like sequences
		if digits >= 10 && digits <= 11 {
			return "[PHONE]"
		}
		return match
	})
	return strings.TrimSpace(s)
}

// TruncateUTF8 truncates a string to at most maxRunes runes.
func TruncateUTF8(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxRunes])
}

// SanitizeQuery enforces mask -> truncate(255) order.
func SanitizeQuery(s string) string {
	masked := MaskPII(s)
	return TruncateUTF8(masked, searchLogMaxLen)
}

// Log enqueues a search log entry without blocking. Drops on full buffer.
func (sl *SearchLogger) Log(queryRaw string, res *SearchResult, latencyMs int64, modelMode string) {
	sl.LogWithShadow(queryRaw, res, latencyMs, modelMode, nil)
}

// LogWithShadow enqueues a search log entry with optional shadow_diff_json payload.
func (sl *SearchLogger) LogWithShadow(queryRaw string, res *SearchResult, latencyMs int64, modelMode string, shadowDiffJSON []byte) {
	if sl == nil || sl.db == nil {
		return
	}
	trimmed := strings.TrimSpace(queryRaw)
	if utf8.RuneCountInString(trimmed) < 2 {
		return
	}
	if IsScannerNoise(trimmed) {
		return
	}

	if modelMode == "" {
		modelMode = "dict"
	}

	var filterJSON []byte
	var countsNew, countsUsed int
	var queryNorm string
	if res != nil {
		countsNew = res.Counts.New
		countsUsed = res.Counts.Used
		queryNorm = TruncateUTF8(MaskPII(normalizeQuery(trimmed)), searchLogMaxLen)
		if b, err := json.Marshal(res.Filter); err == nil {
			filterJSON = b
		}
	}

	entry := SearchLogEntry{
		Env:              sl.env,
		QueryRaw:         SanitizeQuery(trimmed),
		QueryNorm:        queryNorm,
		ParsedFilterJSON: filterJSON,
		CountsNew:        countsNew,
		CountsUsed:       countsUsed,
		IsZeroResult:     countsNew == 0 && countsUsed == 0,
		LatencyMs:        latencyMs,
		ModelMode:        modelMode,
		ShadowDiffJSON:   shadowDiffJSON,
	}

	select {
	case sl.ch <- entry:
	default:
		n := sl.dropped.Add(1)
		if n == 1 || n%100 == 0 {
			log.Printf("search_logger: buffer full, dropped=%d", n)
		}
	}
}

// Shutdown flushes remaining buffered entries and stops the background goroutine.
func (sl *SearchLogger) Shutdown() {
	if sl == nil {
		return
	}
	sl.once.Do(func() {
		close(sl.ch)
		sl.wg.Wait()
	})
}

func (sl *SearchLogger) run() {
	defer sl.wg.Done()
	ticker := time.NewTicker(searchLogFlushEvery)
	defer ticker.Stop()

	batch := make([]SearchLogEntry, 0, searchLogBatchSize)
	flush := func() {
		if len(batch) == 0 {
			return
		}
		sl.writeBatch(batch)
		batch = batch[:0]
	}

	for {
		select {
		case entry, ok := <-sl.ch:
			if !ok {
				flush()
				return
			}
			batch = append(batch, entry)
			if len(batch) >= searchLogBatchSize {
				flush()
			}
		case <-ticker.C:
			flush()
		}
	}
}

func (sl *SearchLogger) writeBatch(batch []SearchLogEntry) {
	if len(batch) == 0 || sl.db == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var sb strings.Builder
	sb.WriteString("INSERT INTO cis_search_logs (env, query_raw, query_norm, parsed_filter_json, counts_new, counts_used, is_zero_result, latency_ms, model_mode, shadow_diff_json) VALUES ")

	args := make([]interface{}, 0, len(batch)*10)
	for i, e := range batch {
		if i > 0 {
			sb.WriteString(",")
		}
		sb.WriteString("(?,?,?,?,?,?,?,?,?,?)")
		var filterArg interface{}
		if len(e.ParsedFilterJSON) > 0 {
			filterArg = string(e.ParsedFilterJSON)
		}
		var shadowArg interface{}
		if len(e.ShadowDiffJSON) > 0 {
			shadowArg = string(e.ShadowDiffJSON)
		}
		zero := 0
		if e.IsZeroResult {
			zero = 1
		}
		args = append(args, e.Env, e.QueryRaw, e.QueryNorm, filterArg, e.CountsNew, e.CountsUsed, zero, e.LatencyMs, e.ModelMode, shadowArg)
	}

	if _, err := sl.db.ExecContext(ctx, sb.String(), args...); err != nil {
		n := sl.errors.Add(1)
		if n == 1 || n%50 == 0 {
			log.Printf("search_logger: batch insert error (count=%d): %v", n, err)
		}
	}
}

// CleanupOldSearchLogs deletes records older than 90 days in batches of 5000.
func (s *Service) CleanupOldSearchLogs() (int64, error) {
	if s.db == nil {
		return 0, nil
	}
	var totalDeleted int64
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		res, err := s.db.ExecContext(ctx, "DELETE FROM cis_search_logs WHERE created_at < NOW() - INTERVAL 90 DAY LIMIT 5000")
		cancel()
		if err != nil {
			return totalDeleted, err
		}
		affected, _ := res.RowsAffected()
		totalDeleted += affected
		if affected < 5000 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	return totalDeleted, nil
}
