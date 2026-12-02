<?php
$arRes = !empty($currentRoute->id) ? $app->Lands->getLand($currentRoute->id) : [];
if ( !is_array($arRes) ) $arRes = [];
?>

<!-- Content Header (Page header) -->
<section class="content-header">
  <h1><?=$app->Lands->AppInfo()->ru_name?> <small>Настройки приложения</small></h1>
</section>

<!-- Main content -->
<section class="content">
  
    <div class="row">
    
        <div class="col-md-12">

        <?php if ( $POSTRes ) HTML::Error( $POSTRes ); ?>
            <?php
                $formSet = [
                    'title' => '',
                    'name' => 'formLandsSettings',
                    'description' => !empty($arRes['id']) ? '<a href="/lands/content/edit/'.$arRes['id'].'/" class="btn btn-info btn-flat"><i class="fa fa-edit" aria-hidden="true"></i> Редактировать контент</a><hr />Токен: '.($arRes['token'] ?? '') : '',
                    'tabs' => [
                        [
                            'title' => 'Основное',
                            'fields' => [
                                [
                                    'type' => 'hidden',
                                    'name' => 'token',
                                    'value' => $arRes['token'] ?? '',
                                ],
                                [
                                    'type' => 'text',
                                    'name' => 'ru_name',
                                    'placeholder' => 'Название',
                                    'value' => $arRes['ru_name'] ?? '',
                                    'class' => ''
                                ],
                                [
                                    'type' => 'select',
                                    'name' => 'site_id',
                                    'multiple' => false,
                                    'placeholder' => 'Сайт',
                                    'value' => [$arRes['site_id'] ?? ''],
                                    'items' => $userSites['sites'],
                                    'class' => '',
                                    'first_empty' => true
                                ],
                                [
                                    'type' => 'select',
                                    'name' => 'dc_id[]',
                                    'multiple' => true,
                                    'placeholder' => 'Дилерский центр',
                                    'value' => !empty($arRes['id']) ? $app->Lands->getLandDCsIDs($arRes['id']) : [],
                                    'items' => $app->getUserDCs($authUser),
                                    'class' => '',
                                    'first_empty' => true
                                ],
                                [
                                    'type' => 'text',
                                    'name' => 'url',
                                    'placeholder' => 'URL',
                                    'value' => $arRes['url'] ?? '',
                                    'class' => ''
                                ],
                            ],
                        ],
                        [
                            'title' => 'Виджеты',
                            'fields' => [
                                [
                                    'type' => 'delimiter',
                                    'value' => 'Настройки виджетов',
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_eh',
                                    'placeholder' => 'Использование Персонального помощника',
                                    'value' => $arRes['use_eh'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Персонального помощника',
                                            'value' => $arRes['use_eh']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'delimiter',
                                    'value' => '',
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_lg',
                                    'placeholder' => 'Использование Генератора клиентов',
                                    'value' => $arRes['use_lg'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Генератора клиентов',
                                            'value' => $arRes['use_lg']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_cb',
                                    'placeholder' => 'Использование Обратного звонка',
                                    'value' => $arRes['use_cb'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Обратного звонка',
                                            'value' => $arRes['use_cb']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_nv',
                                    'placeholder' => 'Использование Построения маршрута',
                                    'value' => (int)($arRes['use_nv'] ?? 0),
                                    'items' => [
                                        [
                                            'text' => 'Использование Построения маршрута',
                                            'value' => (int)($arRes['use_nv'] ?? 0)
                                        ],
                                    ],
                                    'description' => 'Координаты берутся из привязанного ДЦ. Если привязано 0 или больше 1 активного ДЦ, кнопка маршрута в виджете скрывается.',
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_ch',
                                    'placeholder' => 'Использование Онлайн-консультанта',
                                    'value' => $arRes['use_ch'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Онлайн-консультанта',
                                            'value' => $arRes['use_ch']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_qz',
                                    'placeholder' => 'Использование Квиза',
                                    'value' => $arRes['use_qz'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Квиза',
                                            'value' => $arRes['use_qz']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_ms',
                                    'placeholder' => 'Использование Мессенджера',
                                    'value' => $arRes['use_ms'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Мессенджера',
                                            'value' => $arRes['use_ms']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'delimiter',
                                    'value' => false,
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_av',
                                    'placeholder' => 'Использование АВН',
                                    'value' => (int)($arRes['use_av'] ?? 0),
                                    'items' => [
                                        [
                                            'text' => 'Использование АВН',
                                            'value' => (int)($arRes['use_av'] ?? 0)
                                        ],
                                    ],
                                    'class' => ''
                                ],
                                [
                                    'type' => 'text',
                                    'name' => 'cis_link',
                                    'placeholder' => 'Ссылка на витрину АВН',
                                    'value' => $arRes['cis_link'] ?? '',
                                    'description' => 'Приоритет: ссылка лендинга -> ссылка привязанного ДЦ (если 1 ДЦ) -> ссылка из общих настроек виджетов сайта (при включённом АВН).',
                                    'class' => ''
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'use_ht',
                                    'placeholder' => 'Использование Горячих предложений',
                                    'value' => $arRes['use_ht'],
                                    'items' => [
                                        [
                                            'text' => 'Использование Горячих предложений',
                                            'value' => $arRes['use_ht']
                                        ],
                                    ],
                                    'class' => ''
                                ],
                            ],
                        ],
                        [
                            'title' => 'Аналитика и CallTouch',
                            'fields' => [
                                [
                                    'type' => 'delimiter',
                                    'value' => 'Аналитика и CallTouch',
                                ],
                                [
                                    'type' => 'text',
                                    'name' => 'yandex_id',
                                    'placeholder' => 'Yandex ID',
                                    'value' => $arRes['yandex_id'] ?? '',
                                    'class' => ''
                                ],
                                [
                                    'type' => 'text',
                                    'name' => 'calltouch_id',
                                    'placeholder' => 'CallTouch ID',
                                    'value' => $arRes['calltouch_id'] ?? '',
                                    'class' => ''
                                ],
                            ],
                        ],
                        [
                            'title' => 'Обработка заявок',
                            'fields' => [
                                [
                                    'type' => 'delimiter',
                                    'value' => 'Обработка заявок',
                                ],
                                [
                                    'type' => 'checkbox',
                                    'name' => 'send_email',
                                    'placeholder' => 'Отправлять на почту',
                                    'value' => (int)$arRes['send_email'],
                                    'items' => [
                                        [
                                            'text' => 'Отправлять на почту',
                                            'value' => (int)$arRes['send_email']
                                        ],
                                    ],
                                ],
                                [
                                    'type' => 'textarea',
                                    'name' => 'recipients',
                                    'placeholder' => 'Получатели',
                                    'value' => $arRes['recipients'],
                                    'rows' => 3,
                                ],
                            ],
                        ],
                    ],

                    'submit' => [
                        'class' => 'primary',
                        'text' => 'Отправить'
                    ],
                ];
            ?>
            <?php HTML::TabsForm( $formSet, $arRes['id'] ); ?>
      
        </div> 
    </div>

</section>
<!-- /.content -->