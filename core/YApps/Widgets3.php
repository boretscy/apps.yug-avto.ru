<?php

	class Widgets3 extends App {
        

        ///////////////////////////////////////////////////////////////////////////////////////////
        // Init ///////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////

		public function __construct( $arConf, SafeMySQL &$mysql, $mssql = false, $mailer = false) {
  
			$this->MySQL	= &$mysql;
			$this->Conf		= (object)$arConf['modules'][get_class($this)];
			$this->Mailer	= &$mailer;
			$this->Yandex	= (object)$arConf['App']['Yandex'];
		}
        

        ///////////////////////////////////////////////////////////////////////////////////////////
        // System /////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////

		public function AppInfo() {
	
			return (object)$this->MySQL->getRow('SELECT * FROM yapps_apps WHERE class = ?s', get_class($this));
		}
	
		public function getConf() {
	
			return $this->Conf;
        }



        ///////////////////////////////////////////////////////////////////////////////////////////
        // Types //////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function getTypes() {
			
			return $this->MySQL->getAll('SELECT * FROM yapps_app_widgets_v3_types');
		}

		public function getTypesIDs() {
			
			return $this->MySQL->getCol('SELECT id FROM yapps_app_widgets_v3_types');
		}
		
		public function getTypeById( $id ) {
			
			return $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_types WHERE id = ?i', (int)$id);
		}
		
		public function getTypeByKey( $key ) {
			
			return $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_types WHERE keyword = ?s', (string)$key);
		}



        ///////////////////////////////////////////////////////////////////////////////////////////
        // Recipients /////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function getWidgetRecipients( $id ) {
			
			return $this->MySQL->getCol('SELECT recipient FROM yapps_app_widgets_v3_recipients WHERE widget_id = ?i', (int)$id);
		}
		
		public function setWidgetRecipients( $recipients, $widget_id ) {
			
			$this->MySQL->query('DELETE FROM yapps_app_widgets_v3_recipients WHERE widget_id = ?i', $widget_id);
			foreach ( Helper::findEmails($recipients) as $email ) $this->MySQL->query('INSERT INTO yapps_app_widgets_v3_recipients SET ?u', ['widget_id'=>$widget_id, 'recipient'=>$email]);
		}



        ///////////////////////////////////////////////////////////////////////////////////////////
        // Settings ///////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function getSettings( $sites = false ) {
			
			if ( $sites ) foreach ( $sites as $k => $s ) $sites[$k]['settings'] = $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', $s['id']);
			return $sites;
		}
		
		public function getSettingsById( $site_id ) {
			
			$res = $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', (int)$site_id);
			$res['shutdown'] = $this->getSetsShutdowns( $res['site_id'] );
			
			return $res;
		}
		
		public function getSettingsByHost( $host ) {
			
			$res = $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', $this->YApps_GetSiteByHost($host)->id);
			
			return $res;
		}
		
		public function getSettingsByShowroom( $url ) {
			
			$res = $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', $this->YApps_GetShowroomByUrl( $url )['site_id']);
			
			return $res;
		}
		
		public function setSettings( $POST) {
			
			$arIns = $POST;
			unset( $arIns['form'], $arIns['active'], $arIns['use_libs'], $arIns['use_cb'], $arIns['use_lg'], $arIns['use_nv'], $arIns['use_cis'], $arIns['term_checked'], $arIns['shutdown'] );
            $arIns['active'] = ( !empty($POST['active']) && $POST['active'] == 'on' ) ? 1 : 0;
            $arIns['use_libs'] = ( !empty($POST['use_libs']) && $POST['use_libs'] == 'on' ) ? 1 : 0;
            $arIns['use_cb'] = ( !empty($POST['use_cb']) && $POST['use_cb'] == 'on' ) ? 1 : 0;
            $arIns['use_lg'] = ( !empty($POST['use_lg']) && $POST['use_lg'] == 'on' ) ? 1 : 0;
            $arIns['use_nv'] = ( !empty($POST['use_nv']) && $POST['use_nv'] == 'on' ) ? 1 : 0;
            $arIns['use_cis'] = ( !empty($POST['use_cis']) && $POST['use_cis'] == 'on' ) ? 1 : 0;
            $arIns['term_checked'] = ( !empty($POST['term_checked']) && $POST['term_checked'] == 'on' ) ? 1 : 0;
			
			if ( $this->MySQL->getOne('SELECT id FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', (int)$POST['site_id']) ) {
				
				$this->MySQL->query('UPDATE yapps_app_widgets_v3_settings SET ?u WHERE site_id = ?i', $arIns, (int)$POST['site_id']);
				
			} else {
				
				$this->MySQL->query('INSERT INTO yapps_app_widgets_v3_settings SET ?u', $arIns);
			}
			
			$this->setSetsShutdowns( $POST['shutdown'] ?? [], $arIns['site_id'] );
			
			return Helper::getRes(0);
		}
		
		public function delSettings( $id ) {
			
			$res = ($this->MySQL->query('DELETE FROM yapps_app_widgets_v3_settings WHERE site_id = ?i', (int)$id)) ? 0 : 41;
			$res = ($this->MySQL->query('DELETE FROM yapps_app_widgets_v3_recipients WHERE site_id = ?i', (int)$id)) ? 0 : 41;
			return Helper::getRes($res);
		}
		
		public function activateSets($id, $action = true) {
			
			$arIns['active'] = ( $action ) ? 1 : 0;
			return ( $id == 'all' ) ? $this->MySQL->query('UPDATE yapps_app_widgets_v3_settings SET ?u', $arIns) : $this->MySQL->query('UPDATE yapps_app_widgets_v3_settings SET ?u WHERE site_id = ?i', $arIns, (int)$id);
		}



        ///////////////////////////////////////////////////////////////////////////////////////////
        // Shutdowns //////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function setSetsShutdowns( $shuts, $site_id ) {
			
			$this->MySQL->query('DELETE FROM yapps_app_widgets_shutdowns WHERE site_id = ?i', (int)$site_id);
			if ( empty($shuts) || !is_array($shuts) ) return;
			$arIns['site_id'] = (int)$site_id;
			foreach ( $shuts as $sh ) {
				if ( empty($sh) ) continue;
				$shArr = explode(' - ', (string)$sh);
				if ( count($shArr) < 2 ) continue;
				$arIns['start'] = strtotime($shArr[0]);
				$arIns['end'] = strtotime($shArr[1]);
				
				$this->MySQL->query('INSERT INTO yapps_app_widgets_shutdowns SET ?u', $arIns);
			}
		}
		
		public function getShutdowns( $id ) {
			
			return $this->MySQL->getAll('SELECT * FROM yapps_app_widgets_shutdowns WHERE site_id = ?i', (int)$id);
		}
		
		public function getSetsShutdowns( $id ) {
			
			$res = [];
			$shuts = $this->getShutdowns($id);
			if ( !empty($shuts) && is_array($shuts) ) {
				foreach( $shuts as $sh ) $res[] = date('Y-m-d H:i', $sh['start']).' - '.date('Y-m-d H:i', $sh['end']);
			}
			
			return $res;
		}
		
		public function isShutdownBySite( $site_id ) {
			
			return $this->MySQL->getOne('SELECT id FROM yapps_app_widgets_shutdowns WHERE site_id = ?i AND start <= ?i AND end >= ?i', (int)$site_id, time(), time());	
		}



        ///////////////////////////////////////////////////////////////////////////////////////////
        // Urls ///////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function getUrls( $widget_id ) {
			
			return $this->MySQL->getCol('SELECT value FROM yapps_app_widgets_v3_urls WHERE widget_id = ?i', $widget_id);
		}
		
		public function setUrls( $urls, $widget_id ) {
			
			$this->MySQL->query('DELETE FROM yapps_app_widgets_v3_urls WHERE widget_id = ?i', (int)$widget_id);
			if ( empty($urls) || !is_array($urls) ) return 1;
			foreach ( $urls as $url ) {
				if ( $url ) {
					$this->MySQL->query(
						'INSERT INTO yapps_app_widgets_v3_urls SET ?u',
						[
							'widget_id' => (int)$widget_id,
							'value' => ( $this->YApps_GetLandIdByUrl( Helper::parseHostLink($url) ) ) ? Helper::parseHostLink($url) : Helper::parseWidgetURL($url)
						]
					);
				}
			}
			
			return 1;
		}




        ///////////////////////////////////////////////////////////////////////////////////////////
        // Widgets ////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////
		
		public function getAllWidgets() {
			
			return $this->MySQL->getAll('SELECT * FROM yapps_app_widgets_v3');
		}
		
		public function getWidgetsByType( $type ) {
			
			return $this->MySQL->getAll('SELECT * FROM yapps_app_widgets_v3 WHERE type_id = ?i AND site_id IN (?a)', (int)$type, $GLOBALS['USER_SITES']['sites_ids']);
		}
		
		public function getAllWidgetsByType( $type ) {
			
			return $this->MySQL->getAll('SELECT * FROM yapps_app_widgets_v3 WHERE type_id = ?i', (int)$type);
		}

		public function getWidgetById( $id ) {
			
			$res = $this->MySQL->getRow('SELECT * FROM yapps_app_widgets_v3 WHERE id = ?i', (int)$id);
			$res['recipients'] = $this->getWidgetRecipients( (int)$id );
			$res['url'] = $this->getUrls( (int)$id );
			
			return $res;
		}

		public function setWidget( $POST, $FILES = false ) {

			$arIns = $POST;
			unset($arIns['form'], $arIns['active'], $arIns['recipients'], $arIns['id'], $arIns['public_key'], $arIns['cb_url'], $arIns['lg_url'], $arIns['lg_timer_use']);
			$arIns['active'] = ( !empty($POST['active']) && $POST['active'] == 'on' ) ? 1 : 0;

			$arIns['public_key'] = ( !empty($POST['public_key']) ) ? $POST['public_key'] : md5( $this->Conf->Secret.'_'.($POST['ru_name'] ?? $POST['name'] ?? '').'_'.time() );
			
			$arIns['type_id'] = (int)($POST['type_id'] ?? 0);
			$arIns['site_id'] = (int)($POST['site_id'] ?? 0);
			
			$arIns['lg_timer_use'] = ( !empty($POST['lg_timer_use']) && $POST['lg_timer_use'] == 'on' ) ? 1 : 0;
			$arIns['lg_timer'] = !empty($POST['lg_timer']) ? (int)strtotime((string)$POST['lg_timer']) : 0;

			$widget = [];
			if ( !empty($POST['id']) ) {
				$widget = $this->getWidgetById( $POST['id'] );
			}
			
			if ( !empty($arIns['public_key']) && preg_match('/^[a-f0-9]{32}$/', $arIns['public_key']) ) {
				$widgetUploadDir = __DIR__.'/../..'.$this->Conf->FileDir.'/'.$arIns['public_key'];

				$imageFields = ['lg_image_back', 'lg_image_front', 'cb_image_back', 'cb_image_front'];
				foreach ( $imageFields as $field ) {
					if ( $FILES && isset($FILES[$field]) && $FILES[$field]['error'] === 0 && !empty($FILES[$field]['name']) ) {
						if ( !file_exists($widgetUploadDir) ) {
							mkdir( $widgetUploadDir, 0775, true );
						}
						if ( !empty($POST['id']) && !empty($widget[$field]) ) {
							$oldFileName = basename(parse_url($widget[$field], PHP_URL_PATH));
							$oldFilePath = $widgetUploadDir.'/'.$oldFileName;
							if ( !empty($oldFileName) && is_file($oldFilePath) ) {
								@unlink( $oldFilePath );
							}
						}

						$destFile = $widgetUploadDir.'/'.$FILES[$field]['name'];
						if ( move_uploaded_file( $FILES[$field]['tmp_name'], $destFile ) ) {
							$arIns[$field] = ($_SERVER['REQUEST_SCHEME'] ?? 'https').'://'.$_SERVER['HTTP_HOST'].$this->Conf->FileDir.'/'.$arIns['public_key'].'/'.$FILES[$field]['name'];
						}
					}
				}
			}
			
			if ( !empty($POST['id']) ) {
				$lastId = (int)$POST['id'];
				$this->MySQL->query('UPDATE yapps_app_widgets_v3 SET ?u WHERE id = ?i', $arIns, $lastId);
			} else {
				$this->MySQL->query('INSERT INTO yapps_app_widgets_v3 SET ?u', $arIns);
				$lastId = $this->MySQL->insertId();
			}

			if ( isset($POST['recipients']) ) $this->setWidgetRecipients( (string)$POST['recipients'], $lastId );
			if ( !empty($POST['lg_url']) ) $this->setUrls( $POST['lg_url'], $lastId );
			if ( !empty($POST['cb_url']) ) $this->setUrls( $POST['cb_url'], $lastId );
			
			$return = Helper::getRes(0);
			$return->redirect = '/widgets_v3/'.mb_strtolower((string)$this->getTypeById( $arIns['type_id'] )['keyword']).'/edit/'.$lastId.'/';

			return $return;
		}

		private function resolveLandingContext( $URL ) {
			$host = parse_url((string)$URL, PHP_URL_HOST) ?: '';
			$landId = $this->YApps_GetLandIdByUrl($URL);
			if ( !$landId && $host !== '' ) {
				$landId = $this->YApps_GetLandIdByUrl('https://'.$host.'/');
			}

			$land = $landId ? $this->YApps_GetLandSettings($landId) : false;
			if ( !is_array($land) || empty($land['id']) ) {
				$land = false;
			}

			$landDCs = $land ? $this->YApps_GetActiveLandDCs($land['id']) : [];
			if ( !is_array($landDCs) ) {
				$landDCs = [];
			}

			return [
				'host' => $host,
				'land' => $land,
				'dcs'  => $landDCs,
			];
		}

		private function selectWidgetMatch( $sets, $url, $typeId, $land = false ) {
			$siteId = (int)($sets['site_id'] ?? 0);
			if ( !$siteId || $this->isShutdownBySite($siteId) ) {
				return ['id' => false, 'is_exact_url' => false];
			}

			if ( (int)$typeId === 1 ) {
				$tz = new \DateTimeZone('Europe/Moscow');
				$now = new \DateTime('now', $tz);
				$start = new \DateTime('today ' . $this->Conf->Defaults['CB']['work_start'], $tz);
				$end = new \DateTime('today ' . $this->Conf->Defaults['CB']['work_end'], $tz);
				if ( $now < $start || $now > $end ) {
					return ['id' => false, 'is_exact_url' => false];
				}
			}

			$parsedUrl = $land ? Helper::parseHostLink($url) : Helper::parseWidgetURL($url);
			if ( !empty($parsedUrl) ) {
				$exactId = $this->MySQL->getOne(
					'SELECT w.id FROM yapps_app_widgets_v3 w INNER JOIN yapps_app_widgets_v3_urls u ON u.widget_id = w.id WHERE w.site_id = ?i AND w.active = 1 AND w.type_id = ?i AND u.value = ?s ORDER BY w.id DESC LIMIT 1',
					$siteId, (int)$typeId, $parsedUrl
				);
				if ( $exactId ) {
					return ['id' => (int)$exactId, 'is_exact_url' => true];
				}
			}

			$rootId = $this->MySQL->getOne(
				'SELECT w.id FROM yapps_app_widgets_v3 w INNER JOIN yapps_app_widgets_v3_urls u ON u.widget_id = w.id WHERE w.site_id = ?i AND w.active = 1 AND w.type_id = ?i AND u.value = ?s ORDER BY w.id DESC LIMIT 1',
				$siteId, (int)$typeId, '/'
			);
			if ( $rootId ) {
				return ['id' => (int)$rootId, 'is_exact_url' => false];
			}

			if ( (int)$typeId === 1 ) {
				$fallbackId = $this->MySQL->getOne(
					'SELECT id FROM yapps_app_widgets_v3 WHERE site_id = ?i AND active = 1 AND type_id = 1 ORDER BY id DESC LIMIT 1',
					$siteId
				);
				if ( $fallbackId ) {
					return ['id' => (int)$fallbackId, 'is_exact_url' => false];
				}
			}

			return ['id' => false, 'is_exact_url' => false];
		}

		public function selectCB( $sets, $url, $land = false ) {

			return $this->selectWidgetMatch( $sets, $url, 1, $land )['id'];
		}

		public function selectLG( $sets, $url, $land = false ) {

			return $this->selectWidgetMatch( $sets, $url, 2, $land )['id'];
		}

		public function delWidget( $id ) {
			
			$widget = $this->getWidgetById( $id );
			
			$this->MySQL->query('DELETE FROM yapps_app_widgets_v3 WHERE id = ?i', (int)$id);
			$this->MySQL->query('DELETE FROM yapps_app_widgets_v3_recipients WHERE widget_id = ?i', (int)$id);
			$this->MySQL->query('DELETE FROM yapps_goals WHERE widget_id = ?i', (int)$id);
			$this->MySQL->query('DELETE FROM yapps_app_widgets_v3_urls WHERE widget_id = ?i', (int)$id);
			
			if ( !empty($widget['public_key']) && preg_match('/^[a-f0-9]{32}$/', $widget['public_key']) ) {
				$widgetDir = __DIR__.'/../..'.$this->Conf->FileDir.'/'.$widget['public_key'];
				if ( is_dir($widgetDir) ) {
					Helper::removeDirectory( $widgetDir );
				}
			}
			
			return Helper::getRes(0);
		}


        

        ///////////////////////////////////////////////////////////////////////////////////////////
        // API ////////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////

		public function getScript( $user, $URL ) {

			$ctx = $this->resolveLandingContext( $URL );
			$host = $ctx['host'];
			$land = $ctx['land'];
			$landDCs = $ctx['dcs'];

			if ( $land ) {
				$landSite = $this->YApps_GetSiteByID($land['site_id']);
				if ( !empty($landSite['url']) ) $host = $landSite['url'];
			}

			$settings = $this->getSettingsByHost( $host );
			if ( !$settings ) $settings = $this->getSettingsByShowroom( $URL );

			$site = ( !empty($settings) && is_array($settings) && !empty($settings['site_id']) )
				? $this->YApps_GetSiteByID($settings['site_id'])
				: false;

			if ( $land && !empty($site) && is_array($site) ) {
				$siteCtId = trim((string)($site['calltouch_id'] ?? ''));
				$landCtId = trim((string)($land['calltouch_id'] ?? ''));
				if ( $landCtId !== '' ) {
					$site['calltouch_id'] = $landCtId;
					if ( $siteCtId !== '' && $landCtId !== $siteCtId ) {
						$site['calltouch_sess'] = '';
					}
				}
				if ( !empty($land['yandex_id']) ) {
					$site['yandex_id'] = trim((string)$land['yandex_id']);
				}
			}
			
			if ( !empty($settings['active']) &&
				( !$land ||
					( !empty($land['use_lg']) || !empty($land['use_cb']) || !empty($land['use_nv']) || !empty($land['use_av']) )
				)
			) {
				$useCB = $land ? !empty($land['use_cb']) : !empty($settings['use_cb']);
				$useLG = $land ? !empty($land['use_lg']) : !empty($settings['use_lg']);
				$useNV = $land ? !empty($land['use_nv']) : !empty($settings['use_nv']);
				$useCIS = $land ? !empty($land['use_av']) : !empty($settings['use_cis']);

				$widget = ['CB' => false, 'LG' => false, 'NV' => false, 'CIS' => false];

				if ( $useCB ) {
					$id = $this->selectCB( $settings, $URL, $land );
					$widget['CB'] = ( $id ) ? $this->getWidgetById( $id ) : false;
				}

				if ( $useLG ) {
					$id = $this->selectLG( $settings, $URL, $land );
					$widget['LG'] = ( $id ) ? $this->getWidgetById( $id ) : false;
					if ( !empty($widget['LG']['lg_timer_use']) && (int)$widget['LG']['lg_timer'] <= time() ) {
						$widget['LG'] = false;
					}
				}

				if ( $useNV ) {
					if ( $land ) {
						if ( count($landDCs) === 1 && !empty($landDCs[0]['coords_lat']) && !empty($landDCs[0]['coords_lon']) ) {
							$widget['NV'] = [
								'coords_lat' => trim((string)$landDCs[0]['coords_lat']),
								'coords_lon' => trim((string)$landDCs[0]['coords_lon']),
							];
						}
					} elseif ( !empty($settings['nv_coords_lat']) && !empty($settings['nv_coords_lon']) ) {
						$widget['NV'] = [
							'coords_lat' => trim((string)$settings['nv_coords_lat']),
							'coords_lon' => trim((string)$settings['nv_coords_lon']),
						];
					}
				}

				if ( $useCIS ) {
					$cisLink = '';
					if ( $land ) {
						$cisLink = trim((string)($land['cis_link'] ?? ''));
						if ( $cisLink === '' && count($landDCs) === 1 ) {
							$cisLink = trim((string)($landDCs[0]['cis_link'] ?? ''));
						}
						if ( $cisLink === '' ) {
							$cisLink = trim((string)($settings['cis_link'] ?? ''));
						}
					} else {
						$cisLink = trim((string)($settings['cis_link'] ?? ''));
					}
					if ( $cisLink !== '' ) {
						$widget['CIS'] = ['link' => $cisLink];
					}
				}

				if ( empty($widget['CB']) && empty($widget['LG']) && empty($widget['NV']) && empty($widget['CIS']) ) {
					return '';
				}
				
				// HTML
				$html['res'] = file_get_contents(__DIR__.'/html/'.get_class($this).'.html');
				$html['buttons']['CB'] = ( !empty($widget['CB']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/Buttons/CB.html') : '';
				$html['buttons']['LG'] = ( !empty($widget['LG']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/Buttons/LG.html') : '';
				$html['buttons']['NV'] = ( !empty($widget['NV']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/Buttons/NV.html') : '';
				$html['buttons']['CIS'] = ( !empty($widget['CIS']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/Buttons/CIS.html') : '';
				$html['widgets']['CB'] = ( !empty($widget['CB']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/CB.html') : '';
				$html['widgets']['LG'] = ( !empty($widget['LG']) ) ? file_get_contents(__DIR__.'/html/'.get_class($this).'/LG.html') : '';

				$html['buttons']['CB'] = str_replace('%% CLUE %%', $settings['cb_clue'] ?? '', $html['buttons']['CB']);
				$html['buttons']['LG'] = str_replace('%% CLUE %%', $settings['lg_clue'] ?? '', $html['buttons']['LG']);
				$html['buttons']['NV'] = str_replace('%% COORDS_LON %%', $widget['NV']['coords_lon'] ?? '', $html['buttons']['NV']);
				$html['buttons']['NV'] = str_replace('%% COORDS_LAT %%', $widget['NV']['coords_lat'] ?? '', $html['buttons']['NV']);
				$html['buttons']['NV'] = str_replace('%% CLUE %%', $settings['nv_clue'] ?? '', $html['buttons']['NV']);
				$html['buttons']['CIS'] = str_replace('%% CIS_LINK %%', $widget['CIS']['link'] ?? '', $html['buttons']['CIS']);
				$html['buttons']['CIS'] = str_replace('%% CLUE %%', $settings['cis_clue'] ?? '', $html['buttons']['CIS']);
                
				$termCheckedClass = !empty($settings['term_checked']) ? 'checked' : '';

				if ( !empty($widget['CB']) ) {
					$html['widgets']['CB'] = str_replace('%% WIDGET_ID %%', $widget['CB']['id'], $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_TITLE %%', (string)($widget['CB']['cb_title'] ?? ''), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_TEXT %%', (string)($widget['CB']['cb_text'] ?? ''), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_BUTTON %%', (string)($widget['CB']['cb_button_text'] ?? ''), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_FORM_SUCCESS %%', (string)($settings['form_success'] ?? ''), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_FORM_ERROR %%', (string)($settings['form_error'] ?? ''), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_IMAGE_BACK %%', (($widget['CB']['cb_image_back'])?:$this->Conf->Defaults['CB']['image_back']), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_IMAGE_FRONT %%', (($widget['CB']['cb_image_front'])?:$this->Conf->Defaults['CB']['image_front']), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_TERM_PERSONAL %%', ((!empty($widget['CB']['term_personal']))?$widget['CB']['term_personal']:($settings['term_personal'] ?? '')), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_TERM_COMMUNICATIONS %%', ((!empty($widget['CB']['term_politic']))?$widget['CB']['term_politic']:($settings['term_communications'] ?? '')), $html['widgets']['CB']);
					$html['widgets']['CB'] = str_replace('%% WIDGET_TERM_CHECKED %%', $termCheckedClass, $html['widgets']['CB']);
					$repl = '';
					$mskHour = (int)(new \DateTime('now', new \DateTimeZone('Europe/Moscow')))->format('H');
					for ( $i = $mskHour; $i < 20; $i++ ) $repl .= "<option value='".$i."' ".(($i == $mskHour)?'selected':'').">".$i."</option>";
					$html['widgets']['CB'] = str_replace('%% WIDGET_HOUR_OPTIONS %%', $repl, $html['widgets']['CB']);
				}
				
				if ( !empty($widget['LG']) ) {
					$html['widgets']['LG'] = str_replace('%% WIDGET_ID %%', $widget['LG']['id'], $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_TITLE %%', (string)($widget['LG']['lg_title'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_SUBTITLE %%', (string)($widget['LG']['lg_subtitle'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_TEXT %%', (string)($widget['LG']['lg_text'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_BUTTON %%', (string)($widget['LG']['lg_button_text'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_FORM_SUCCESS %%', (string)($settings['form_success'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_FORM_ERROR %%', (string)($settings['form_error'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_MARKING %%', ((!empty($widget['LG']['lg_marking']))?'Реклама. '.$widget['LG']['lg_marking']:''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_IMAGE_BACK %%', (string)($widget['LG']['lg_image_back'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_IMAGE_FRONT %%', (string)($widget['LG']['lg_image_front'] ?? ''), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_TERM_PERSONAL %%', ((!empty($widget['LG']['term_personal']))?$widget['LG']['term_personal']:($settings['term_personal'] ?? '')), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_TERM_COMMUNICATIONS %%', ((!empty($widget['LG']['term_politic']))?$widget['LG']['term_politic']:($settings['term_communications'] ?? '')), $html['widgets']['LG']);
					$html['widgets']['LG'] = str_replace('%% WIDGET_TERM_CHECKED %%', $termCheckedClass, $html['widgets']['LG']);
					$repl = '';
					if ( !empty($widget['LG']['lg_timer_use']) ) {
						$timer = Helper::shortTimeout( $widget['LG']['lg_timer'] );
						$repl = file_get_contents(__DIR__.'/html/'.get_class($this).'/Widgets/Timer.html');
						$repl = str_replace('%% D %%', $timer['d'], $repl);
						$repl = str_replace('%% D_D %%', Helper::getWorld($timer['d'], 'd'), $repl);
						$repl = str_replace('%% M %%', $timer['m'], $repl);
						$repl = str_replace('%% M_D %%', Helper::getWorld($timer['m'], 'm'), $repl);
						$repl = str_replace('%% H %%', $timer['h'], $repl);
						$repl = str_replace('%% H_D %%', Helper::getWorld($timer['h'], 'h'), $repl);
						$repl = str_replace('%% S %%', $timer['s'], $repl);
						$repl = str_replace('%% S_D %%', Helper::getWorld($timer['s'], 's'), $repl);
					}
					$html['widgets']['LG'] = str_replace('%% WIDGET_TIMER %%', $repl, $html['widgets']['LG']);
				}

				$html['res'] = str_replace('%% BUTTON_LG %%', $html['buttons']['LG'], $html['res']);
				$html['res'] = str_replace('%% BUTTON_CB %%', $html['buttons']['CB'], $html['res']);
				$html['res'] = str_replace('%% BUTTON_NV %%', $html['buttons']['NV'], $html['res']);
				$html['res'] = str_replace('%% BUTTON_CIS %%', $html['buttons']['CIS'], $html['res']);
				$html['res'] = str_replace('%% WIDGET_CB %%', $html['widgets']['CB'], $html['res']);
				$html['res'] = str_replace('%% WIDGET_LG %%', $html['widgets']['LG'], $html['res']);


				// CSS
				$css = file_get_contents(__DIR__.'/css/'.get_class($this).'.css');
				$css = str_replace('%% COLOR_BG %%', $settings['color_widget_bg'], $css);
				$css = str_replace('%% COLOR_TEXT %%', $settings['color_widget_text'], $css);
				$css = str_replace('%% COLOR_ICON_LIGHT %%', $settings['color_icon_light'], $css);
				$css = str_replace('%% COLOR_ICON_DARK %%', $settings['color_icon_dark'], $css);
				$css = str_replace('%% COLOR_ICON_HOVER_LIGHT %%', $settings['color_icon_hover_light'], $css);
				$css = str_replace('%% COLOR_ICON_HOVER_DARK %%', $settings['color_icon_hover_dark'], $css);
				$css = str_replace('%% COLOR_ICON_HOVER_SHADOW %%', implode(',', Helper::hexToRgb($settings['color_icon_hover_shadow'])), $css);
				$css = str_replace('%% COLOR_ICON_BUTTON %%', implode(',', Helper::hexToRgb($settings['color_icon_button'])), $css);
				$css = str_replace('%% COLOR_ICON_HOVER_BUTTON %%', $settings['color_icon_hover_button'], $css);
				$css = str_replace('%% COLOR_ICON_HOVER_BUTTON_SHADOW %%', implode(',', Helper::hexToRgb($settings['color_icon_hover_button_shadow'])), $css);
				$css = str_replace('%% COLOR_FIELD_BORDER %%', $settings['color_widget_field_border'], $css);
				$css = str_replace('%% COLOR_FIELD_BG %%', $settings['color_widget_field_bg'], $css);
				$css = str_replace('%% COLOR_BUTTON %%', $settings['color_widget_button'], $css);
				$css = str_replace('%% COLOR_BUTTON_TEXT %%', (($settings['color_widget_button_text'])?:$this->Conf->Defaults['Colors']['WidgetButtonText']), $css);
				$css = str_replace('%% COLOR_BUTTON_HOVER %%', $settings['color_widget_button_hover'], $css);
				$css = str_replace('%% COLOR_BUTTON_HOVER_TEXT %%', (($settings['color_widget_button_hover_text'])?:$this->Conf->Defaults['Colors']['WidgetButtonHoverText']), $css);
				$css = str_replace('%% COLOR_TERMS %%', $settings['color_widget_terms'], $css);
				$css = str_replace('%% COLOR_TIMER_BG %%', $settings['color_widget_timer_bg'], $css);
				$css = str_replace('%% COLOR_TIMER_TEXT %%', $settings['color_widget_timer_text'], $css);
				$css = str_replace('%% COLOR_ERROR %%', $settings['color_widget_error'], $css);
				$css = str_replace('%% MARGIN_BOTTOM %%', (($settings['margin_bottom'])?:$this->Conf->Defaults['Margins']['bottom']), $css);
				$css = str_replace('%% MARGIN_RIGHT %%', (($settings['margin_right'])?:$this->Conf->Defaults['Margins']['right']), $css);
				if ( file_exists( __DIR__.'/../../upload/Widgets3/AddStyles/'.$settings['site_id'].'.css' ) )
					$css .= PHP_EOL.file_get_contents( __DIR__.'/../../upload/Widgets3/AddStyles/'.$settings['site_id'].'.css' );

				
				// SCRIPT
				$script = '';
				if ( !empty($settings['use_libs']) ) $script .= file_get_contents(__DIR__.'/../../pub/libs/jquery/3.7.1/jquery.min.js').PHP_EOL;
				$script .= file_get_contents(__DIR__.'/../../pub/libs/jquery-cookie/1.4.1/jquery.cookie.min.js').PHP_EOL;
				$script .= file_get_contents(__DIR__.'/js/'.get_class($this).'.js');

				$scheme = ( (!empty($_SERVER['HTTPS']) && $_SERVER['HTTPS'] !== 'off') || (($_SERVER['REQUEST_SCHEME'] ?? '') === 'https') ) ? 'https' : 'http';
				$apiHost = !empty($_SERVER['HTTP_HOST']) ? $_SERVER['HTTP_HOST'] : 'apps.yug-avto.ru';
				$apiToken = !empty($user->public_key) ? $user->public_key : 'ef6541490c8bb9d481d37020b6a1953e';
				$apiUrl = $scheme.'://'.$apiHost.'/API/stat/?token='.urlencode((string)$apiToken);

				$script = str_replace('%% CSS %%', json_encode(JSMin::minifyCSS($css), JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES), $script);
				$script = str_replace('%% HTML %%', json_encode(JSMin::minifyHTML($html['res']), JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES), $script);
				$script = str_replace('"%% API_URL %%"', json_encode($apiUrl, JSON_UNESCAPED_SLASHES), $script);
				$script = str_replace('"%% FORM_TIMEOUT %%"', (int)($settings['form_timeout'] ?: $this->Conf->Defaults['Form']['Timeout']), $script);
				$script = str_replace('"%% CB_TIMEOUT %%"', (int)($settings['cb_timeout'] ?: $this->Conf->Defaults['CB']['timeout']), $script);
				$script = str_replace('"%% LG_TIMEOUT_1 %%"', (int)($settings['lg_timeout_1'] ?: $this->Conf->Defaults['LG']['timeout_1']), $script);
				$script = str_replace('"%% LG_TIMEOUT_2 %%"', (int)($settings['lg_timeout_2'] ?: $this->Conf->Defaults['LG']['timeout_2']), $script);
				$script = str_replace('%% CT_ID %%', $site['calltouch_id'] ?? '', $script);
				$script = str_replace('%% CT_S %%', $site['calltouch_sess'] ?? '', $script);
				$script = str_replace('"%% YA_ID %%"', (!empty($site['yandex_id']) ? json_encode((string)$site['yandex_id']) : '""'), $script);
				$script = str_replace('"%% CB %%"', (!empty($widget['CB']) ? 'true' : 'false'), $script);
				$script = str_replace('"%% LG %%"', (!empty($widget['LG']) ? 'true' : 'false'), $script);
				$script = str_replace('"%% TERM_CHECKED %%"', (!empty($settings['term_checked']) ? 'true' : 'false'), $script);
				if ( file_exists( __DIR__.'/../../upload/Widgets3/AddStyles/'.$settings['site_id'].'.js' ) )
					$script .= PHP_EOL.file_get_contents( __DIR__.'/../../upload/Widgets3/AddStyles/'.$settings['site_id'].'.js' );
				
				return $script;
			}
			return '';
		}

        

        ///////////////////////////////////////////////////////////////////////////////////////////
        // Stat ///////////////////////////////////////////////////////////////////////////////////
        ///////////////////////////////////////////////////////////////////////////////////////////

		public function pushStat( $POST, $user, $ip ) {
			
            $this->sendForm( $POST );
			return Helper::getRes(0);
        }

		private function sendForm( $arIns ) {
			
			$this->Mailer->CharSet = 'utf-8';
			$this->Mailer->setFrom('widgets@apps.yug-avto.ru', 'Оповещения Юг-Авто Apps. Виджеты.');
			$this->Mailer->ClearAddresses();
			
			$widget = $this->getWidgetById($arIns['Id'] ?? 0);
			$sourceUrl = (string)($arIns['Source'] ?? '');
			$ctx = ($sourceUrl !== '') ? $this->resolveLandingContext($sourceUrl) : ['land' => false, 'dcs' => []];
			$land = $ctx['land'];
			$landDCs = $ctx['dcs'];

			$siteId = !empty($widget['site_id']) ? (int)$widget['site_id'] : (!empty($land['site_id']) ? (int)$land['site_id'] : 0);
			$site = $siteId ? $this->YApps_GetSiteByID($siteId) : [];
			$siteName = is_array($site) ? (string)($site['ru_name'] ?? '') : '';

			$recipients = [];
			if ( $land ) {
				$parsedLandUrl = Helper::parseHostLink($sourceUrl);
				$isPersonalWidget = !empty($widget['id']) && !empty($parsedLandUrl) && (bool)$this->MySQL->getOne(
					'SELECT id FROM yapps_app_widgets_v3_urls WHERE widget_id = ?i AND value = ?s LIMIT 1',
					(int)$widget['id'], $parsedLandUrl
				);

				if ( $isPersonalWidget && !empty($widget['recipients']) && is_array($widget['recipients']) ) {
					$recipients = $widget['recipients'];
				}
				if ( empty($recipients) && !empty($land['recipients']) ) {
					$recipients = Helper::findEmails((string)$land['recipients']);
				}
				if ( empty($recipients) && !empty($landDCs) ) {
					foreach ( $landDCs as $dc ) {
						if ( !empty($dc['recipients']) ) {
							$recipients = array_merge($recipients, Helper::findEmails((string)$dc['recipients']));
						}
					}
				}
				if ( empty($recipients) && !empty($widget['recipients']) && is_array($widget['recipients']) ) {
					$recipients = $widget['recipients'];
				}
			} elseif ( !empty($widget['recipients']) && is_array($widget['recipients']) ) {
				$recipients = $widget['recipients'];
			}

			if ( empty($recipients) ) {
				$recipients = [$this->Conf->Defaults['Recipients']];
			}
			$recipients = array_values(array_unique(array_filter($recipients)));

			foreach ( $recipients as $email ) {
				$this->Mailer->addAddress($email, '');
			}

			$eventName = (string)($arIns['EventName'] ?? '');
			if ( $land ) {
				$dcLabel = (count($landDCs) === 1 && !empty($landDCs[0]['ru_name'])) ? ' ('.$landDCs[0]['ru_name'].')' : '';
				$headerTitle = 'Лендинг: '.($land['ru_name'] ?? $siteName).$dcLabel.'. '.$eventName;
			} else {
				$headerTitle = 'Сайт: '.$siteName.'. '.$eventName;
			}
			
			$this->Mailer->Subject = $headerTitle;

			$message = '<h3>'.$headerTitle.'</h3>';
			if ( !empty($arIns['yapps-widget-form-name']) ) $message .= 'Имя: '.$arIns['yapps-widget-form-name'].'<br />';
			$message .= 'Телефон: '.((!empty($arIns['yapps-widget-form-phone']))?Helper::formatPhoneOut($arIns['yapps-widget-form-phone']):'').'<br />';
			if ( !empty($arIns['yapps-widget-form-time']) ) $message .= 'Время звонка: '.(($arIns['yapps-widget-form-time']!='now')?$arIns['yapps-widget-form-time']:'Сейчас').'<br />';
			
			$message .= '<br /><br />';
			$message .= 'Страница-источник: <a href="'.$sourceUrl.'" target="_blank">'.((!empty($arIns['source_title']))?$arIns['source_title']:$sourceUrl).'</a>';

			$this->Mailer->msgHTML($message);
			
			return $this->Mailer->Send();
		}
		

	}
?>