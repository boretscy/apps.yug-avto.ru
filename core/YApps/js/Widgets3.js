let YappsWidgets = {};
YappsWidgets.api_url = "%% API_URL %%";
YappsWidgets.form_timeout = "%% FORM_TIMEOUT %%";
YappsWidgets.cb_timeout = "%% CB_TIMEOUT %%";
YappsWidgets.lg_timeout_1 = "%% LG_TIMEOUT_1 %%";
YappsWidgets.lg_timeout_2 = "%% LG_TIMEOUT_2 %%";
YappsWidgets.ct_id = "%% CT_ID %%";
YappsWidgets.ct_s = "%% CT_S %%";
YappsWidgets.ya_id = "%% YA_ID %%";
YappsWidgets.css = %% CSS %%;
YappsWidgets.html = %% HTML %%;
YappsWidgets.cb = "%% CB %%";
YappsWidgets.lg = "%% LG %%";
YappsWidgets.term_checked = "%% TERM_CHECKED %%";

YappsWidgets.toBool = function (val) {
    return val === true || val === 1 || val === '1' || val === 'true';
};

YappsWidgets.getApiUrl = function () {
    const rawUrl = typeof YappsWidgets.api_url === 'string' ? YappsWidgets.api_url.trim() : '';
    if (rawUrl && rawUrl.indexOf('%%') === -1) {
        return rawUrl;
    }
    return '/api/v1/widgets/stat';
};

YappsWidgets.getCookie = function (name) {
    if (typeof jQuery.cookie === 'function') {
        return jQuery.cookie(name);
    }
    const prefix = encodeURIComponent(name) + '=';
    const parts = document.cookie ? document.cookie.split('; ') : [];
    for (let i = 0; i < parts.length; i++) {
        if (parts[i].indexOf(prefix) === 0) {
            return decodeURIComponent(parts[i].slice(prefix.length));
        }
    }
    return undefined;
};

YappsWidgets.setCookie = function (name, value) {
    if (typeof jQuery.cookie === 'function') {
        jQuery.cookie(name, value);
        return;
    }
    document.cookie = encodeURIComponent(name) + '=' + encodeURIComponent(value) + '; path=/';
};

(function initDom() {
    const ya_style = document.createElement('style');
    ya_style.type = 'text/css';
    ya_style.innerHTML = YappsWidgets.css || '';
    document.body.appendChild(ya_style);

    const yapps = document.createElement('div');
    yapps.className = 'yapps';
    yapps.innerHTML = YappsWidgets.html || '';
    document.body.append(yapps);
})();

YappsWidgets.eventCalllback = function (e) {
    const el = e.target;
    const clearVal = el.dataset.phoneClear;
    const pattern = el.dataset.phonePattern;
    const matrix_def = '+7 ___ ___ __ __';
    const matrix = pattern ? pattern : matrix_def;
    let i = 0;
    const def = matrix.replace(/\D/g, '');
    let val = el.value.replace(/\D/g, '');
    const requiredLen = (matrix.match(/([_\d])/g) || []).length;

    if (clearVal !== 'false' && e.type === 'blur') {
        if (val.length < requiredLen) {
            el.value = '';
            return;
        }
    }
    if (def.length >= val.length) val = def;
    el.value = matrix.replace(/./g, function (a) {
        return /[_\d]/.test(a) && i < val.length ? val.charAt(i++) : i >= val.length ? '' : a;
    });
};

YappsWidgets.phone_inputs = document.querySelectorAll('[data-phone-pattern]');
for (const elem of YappsWidgets.phone_inputs) {
    for (const ev of ['input', 'blur', 'focus']) {
        elem.addEventListener(ev, YappsWidgets.eventCalllback);
    }
}

YappsWidgets.clearAutoPopups = function () {
    clearTimeout(YappsWidgets.CBTimeout);
    clearTimeout(YappsWidgets.LGTimeout_1);
    clearTimeout(YappsWidgets.LGTimeout_2);
};

YappsWidgets.openWidget = function (type) {
    jQuery('[data-widget-type]').css({display: 'none'});
    jQuery('[data-widget-type="' + type + '"]').css({display: 'block'});
    jQuery('.yapps-widgets-container').css({display: 'flex'});
    jQuery('.yapps-widgets-cover').css({display: 'block'});
};

YappsWidgets.closeWidgets = function () {
    jQuery('[data-widget-type]').css({display: 'none'});
    jQuery('.yapps-widgets-container').css({display: 'none'});
    jQuery('.yapps-widgets-cover').css({display: 'none'});
};

YappsWidgets.schedulePopup = function (cookieName, widgetType, delayMs, enabled) {
    if (!enabled || !delayMs || delayMs <= 0) {
        return null;
    }
    return setTimeout(function () {
        if (
            YappsWidgets.getCookie(cookieName) !== 'Y' &&
            jQuery('[data-widget-type="' + widgetType + '"]').css('display') !== 'block'
        ) {
            YappsWidgets.openWidget(widgetType);
            YappsWidgets.setCookie(cookieName, 'Y');
        }
    }, delayMs);
};

YappsWidgets.scheduleAutoPopups = function () {
    YappsWidgets.clearAutoPopups();

    const lgEnabled = YappsWidgets.toBool(YappsWidgets.lg);
    const cbEnabled = YappsWidgets.toBool(YappsWidgets.cb);
    const lgDelay1 = (Number(YappsWidgets.lg_timeout_1) || 0) * 1000;
    const lgDelay2 = (Number(YappsWidgets.lg_timeout_2) || 0) * 60 * 1000;
    const cbDelay = (Number(YappsWidgets.cb_timeout) || 0) * 1000;

    YappsWidgets.LGTimeout_1 = YappsWidgets.schedulePopup('LGTimeout_1', 'lg', lgDelay1, lgEnabled);
    YappsWidgets.LGTimeout_2 = YappsWidgets.schedulePopup('LGTimeout_2', 'lg', lgDelay2, lgEnabled);
    YappsWidgets.CBTimeout = YappsWidgets.schedulePopup('CBTimeout', 'cb', cbDelay, cbEnabled);
};

YappsWidgets.getCalltouchSessionId = function () {
    try {
        const ctObjName = window.CalltouchDataObject || 'ct';
        const ctObj = window[ctObjName];
        if (ctObj && Array.isArray(ctObj.counters) && ctObj.counters[0]) {
            const dynamicSession = window['call_value_' + ctObj.counters[0]];
            if (dynamicSession) return dynamicSession;
        }
        if (window.call_value) return window.call_value;
        if (YappsWidgets.ct_s && window['call_value_' + YappsWidgets.ct_s]) {
            return window['call_value_' + YappsWidgets.ct_s];
        }
    } catch (e) {}
    return undefined;
};

YappsWidgets.resetForm = function (Form) {
    const formTimeoutSec = Number(YappsWidgets.form_timeout);
    const resetDelay = (formTimeoutSec > 0 ? formTimeoutSec : 5) * 1000;
    const termChecked = YappsWidgets.toBool(YappsWidgets.term_checked);

    clearTimeout(YappsWidgets.resetFormTimeout);
    clearTimeout(YappsWidgets.closeFormTimeout);

    YappsWidgets.resetFormTimeout = setTimeout(function () {
        jQuery(Form).find('input').each(function () {
            jQuery(this).removeClass('error');
            if (jQuery(this).attr('name') === 'yapps-widget-form-time') {
                jQuery(this).val('now');
            } else {
                jQuery(this).val('');
            }
        });
        jQuery(Form).find('.yapps-widget-form-terms-check').each(function () {
            jQuery(this).removeClass('error');
            if (termChecked) {
                jQuery(this).addClass('checked');
            } else {
                jQuery(this).removeClass('checked');
            }
        });
        jQuery(Form).find('.yapps-widget-form-terms-text').removeClass('error');
        jQuery(Form).find('.yapps-widget-success').css({display: 'none'});
        jQuery(Form).find('.yapps-widget-error').css({display: 'none'});
    }, resetDelay);

    YappsWidgets.closeFormTimeout = setTimeout(function () {
        YappsWidgets.closeWidgets();
    }, 5000);
};

jQuery('.yapps-widgets-buttons-item').click(function () {
    const type = jQuery(this).data('type');
    const action = jQuery(this).data('action');
    if (type === 'widget') {
        YappsWidgets.openWidget(action);
        YappsWidgets.clearAutoPopups();
    } else if (type === 'link') {
        YappsWidgets.closeWidgets();
        YappsWidgets.scheduleAutoPopups();
        if (action) {
            window.open(action, '_blank');
        }
    }
    return false;
});

jQuery(document).mouseup(function (e) {
    const el = jQuery('.yapps-widget');
    if (jQuery('.yapps-widgets-container').is(':visible') && !el.is(e.target) && el.has(e.target).length === 0) {
        YappsWidgets.closeWidgets();
        YappsWidgets.scheduleAutoPopups();
    }
});

jQuery('.yapps-widget-close').click(function () {
    YappsWidgets.closeWidgets();
    YappsWidgets.scheduleAutoPopups();
});

jQuery('.yapps-widget-form-terms').click(function () {
    jQuery(this).find('.yapps-widget-form-terms-check').toggleClass('checked');
});

jQuery('.yapps-widget-form-time-toggle-item').click(function () {
    jQuery('.yapps-widget-form-time-toggle-item').removeClass('active');
    jQuery(this).addClass('active');
    const formEl = jQuery(this).closest('.yapps-widget-form');
    if (jQuery(this).data('action') === 'later') {
        jQuery('.yapps-widget-form-time').addClass('active');
        formEl.find('input[name="yapps-widget-form-time"]').val(
            formEl.find('select[name="yapps-widget-form-time-hour"]').val() + ':' + formEl.find('select[name="yapps-widget-form-time-minuts"]').val()
        );
    } else {
        jQuery('.yapps-widget-form-time').removeClass('active');
        formEl.find('input[name="yapps-widget-form-time"]').val('now');
    }
});

jQuery(document).on('change', '.yapps-widget[data-widget-type="cb"] select', function () {
    const formEl = jQuery('.yapps-widget[data-widget-type="cb"]');
    formEl.find('input[name="yapps-widget-form-time"]').val(
        formEl.find('select[name="yapps-widget-form-time-hour"]').val() + ':' + formEl.find('select[name="yapps-widget-form-time-minuts"]').val()
    );
});

(function initCountdownTimer() {
    const $timerEl = jQuery('.yapps-widget-timer');
    if (!$timerEl.length) return;

    let day = Number(jQuery('[data-timer="d"]').data('value'));
    let hour = Number(jQuery('[data-timer="h"]').data('value'));
    let minuts = Number(jQuery('[data-timer="m"]').data('value'));
    let seconds = Number(jQuery('[data-timer="s"]').data('value'));

    if (isNaN(day) || isNaN(hour) || isNaN(minuts) || isNaN(seconds)) return;
    if (day <= 0 && hour <= 0 && minuts <= 0 && seconds <= 0) return;

    const timer = setInterval(function () {
        seconds--;
        if (seconds < 0) {
            seconds = 59;
            minuts--;
            if (minuts < 0) {
                minuts = 59;
                hour--;
                if (hour < 0) {
                    hour = 23;
                    day--;
                    if (day < 0) {
                        day = 0;
                        hour = 0;
                        minuts = 0;
                        seconds = 0;
                        clearInterval(timer);
                    }
                }
            }
        }
        jQuery('[data-timer="d"] .yapps-widget-timer-item-value').text(day);
        jQuery('[data-timer="h"] .yapps-widget-timer-item-value').text(hour);
        jQuery('[data-timer="m"] .yapps-widget-timer-item-value').text(minuts);
        jQuery('[data-timer="s"] .yapps-widget-timer-item-value').text(seconds);
    }, 1000);
})();

jQuery(document).on('click', '[role="YappsSendWidgetForm"]', function () {
    const Form = jQuery(this).parent();
    if (jQuery(Form).data('submitting')) {
        return;
    }

    const SendData = {};
    let Flag = true;

    jQuery(Form).find('input').each(function () {
        const $input = jQuery(this);
        const name = $input.attr('name');
        $input.removeClass('error');
        if (!name) return;

        const val = ($input.val() || '').toString().trim();
        SendData[name] = val;

        if (!val) {
            $input.addClass('error');
            Flag = false;
            return;
        }

        if ($input.is('[data-phone-pattern]')) {
            const pattern = $input.data('phone-pattern') || '+7 ___ ___ __ __';
            const requiredDigits = (String(pattern).match(/([_\d])/g) || []).length || 11;
            if (val.replace(/\D/g, '').length < requiredDigits) {
                $input.addClass('error');
                Flag = false;
            }
        }
    });

    jQuery(Form).find('.yapps-widget-form-terms-check').each(function () {
        jQuery(this).removeClass('error');
        jQuery(this).siblings().removeClass('error');
        if (!jQuery(this).hasClass('checked')) {
            jQuery(this).addClass('error');
            jQuery(this).siblings().addClass('error');
            Flag = false;
        }
    });

    if (!Flag) {
        return;
    }

    jQuery(Form).data('submitting', true);
    jQuery(Form).find('.yapps-widget-cover').css({display: 'flex'});

    const phoneDigits = (SendData['yapps-widget-form-phone'] || '').replace(/[^\d;]/g, '');
    SendData.Id = jQuery(Form).data('widget');
    SendData.AppName = 'Widgets3';
    SendData.EventName = jQuery(Form).parent().data('event-name');
    SendData.Source = location.href;
    SendData.source_title = document.title || '';
    SendData.CT_site_id = YappsWidgets.ct_id;
    SendData.CT_subject = 'Форма виджета ' + SendData.EventName;
    SendData.CT_sessionId = YappsWidgets.getCalltouchSessionId();
    SendData.CT_fio = SendData['yapps-widget-form-name'];
    SendData.CT_phoneNumber = phoneDigits;
    SendData.CT_requestUrl = location.href;
    SendData.CT_api_url = 'https://api.calltouch.ru/calls-service/RestAPI/requests/' + YappsWidgets.ct_id + '/register/';

    jQuery.ajax({
        type: 'POST',
        crossDomain: true,
        url: YappsWidgets.getApiUrl(),
        data: SendData,
        success: function (data) {
            let parsed = null;
            try {
                parsed = (typeof data === 'string') ? JSON.parse(data) : data;
            } catch (e) {}

            jQuery(Form).find('.yapps-widget-cover').css({display: 'none'});
            const isSuccess = Boolean(parsed && (parsed.status === 'success' || parsed.error_code === 0));

            if (isSuccess) {
                jQuery(Form).find('.yapps-widget-success').css({display: 'flex'});

                if (YappsWidgets.ya_id && typeof window.ym === 'function') {
                    try {
                        window.ym(YappsWidgets.ya_id, 'reachGoal', jQuery(Form).data('goal'));
                    } catch (e) {}
                }

                if (YappsWidgets.ct_id) {
                    const ct_data = {
                        fio: SendData['yapps-widget-form-name'],
                        phoneNumber: phoneDigits,
                        subject: 'Форма виджета ' + SendData.EventName,
                        requestUrl: location.href,
                        sessionId: YappsWidgets.getCalltouchSessionId()
                    };
                    jQuery.ajax({
                        url: 'https://api.calltouch.ru/calls-service/RestAPI/requests/' + YappsWidgets.ct_id + '/register/',
                        dataType: 'json',
                        type: 'POST',
                        data: ct_data
                    });
                }
            } else {
                jQuery(Form).find('.yapps-widget-error').css({display: 'flex'});
            }

            YappsWidgets.resetForm(Form);
        },
        error: function () {
            jQuery(Form).find('.yapps-widget-cover').css({display: 'none'});
            jQuery(Form).find('.yapps-widget-error').css({display: 'flex'});
            YappsWidgets.resetForm(Form);
        },
        complete: function () {
            jQuery(Form).data('submitting', false);
        }
    });
});

YappsWidgets.scheduleAutoPopups();

if (jQuery('.yapps-widgets-buttons-item[data-action="cb"]').length > 0) {
    setTimeout(function () {
        setInterval(function () {
            const $cbBtn = jQuery('.yapps-widgets-buttons-item[data-action="cb"]');
            $cbBtn.addClass('show');
            setTimeout(function () {
                $cbBtn.removeClass('show');
            }, 3000);
        }, 15000);
    }, 15000);
}
