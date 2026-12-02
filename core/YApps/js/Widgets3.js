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

let ya_style = document.createElement('style');
ya_style.type = 'text/css';
ya_style.innerHTML = YappsWidgets.css;
document.body.appendChild(ya_style);

let yapps = document.createElement('div');
yapps.className = "yapps";
yapps.innerHTML = YappsWidgets.html;
document.body.append(yapps);

YappsWidgets.eventCalllback = function (e) {
    let el = e.target,
    clearVal = el.dataset.phoneClear,
    pattern = el.dataset.phonePattern,
    matrix_def = "+7 ___ ___ __ __",
    matrix = pattern ? pattern : matrix_def,
    i = 0,
    def = matrix.replace(/\D/g, ""),
    val = e.target.value.replace(/\D/g, "");
    if (clearVal !== 'false' && e.type === 'blur') {
        if (val.length < matrix.match(/([\_\d])/g).length) {
            e.target.value = '';
            return;
        }
    }
    if (def.length >= val.length) val = def;
    e.target.value = matrix.replace(/./g, function (a) {
        return /[_\d]/.test(a) && i < val.length ? val.charAt(i++) : i >= val.length ? "" : a
    });
};

YappsWidgets.phone_inputs = document.querySelectorAll('[data-phone-pattern]');
for (let elem of YappsWidgets.phone_inputs) {
    for (let ev of ['input', 'blur', 'focus']) {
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

YappsWidgets.scheduleAutoPopups = function () {
    YappsWidgets.clearAutoPopups();

    YappsWidgets.LGTimeout_1 = setTimeout(() => {
        if (jQuery.cookie('LGTimeout_1') != 'Y' && jQuery('[data-widget-type="lg"]').css('display') != 'block' && YappsWidgets.lg) {
            YappsWidgets.openWidget('lg');
            jQuery.cookie('LGTimeout_1', 'Y');
        }
    }, YappsWidgets.lg_timeout_1 * 1000);

    YappsWidgets.LGTimeout_2 = setTimeout(() => {
        if (jQuery.cookie('LGTimeout_2') != 'Y' && jQuery('[data-widget-type="lg"]').css('display') != 'block' && YappsWidgets.lg) {
            YappsWidgets.openWidget('lg');
            jQuery.cookie('LGTimeout_2', 'Y');
        }
    }, YappsWidgets.lg_timeout_2 * 60 * 1000);

    YappsWidgets.CBTimeout = setTimeout(() => {
        if (jQuery.cookie('CBTimeout') != 'Y' && jQuery('[data-widget-type="cb"]').css('display') != 'block' && YappsWidgets.cb) {
            YappsWidgets.openWidget('cb');
            jQuery.cookie('CBTimeout', 'Y');
        }
    }, YappsWidgets.cb_timeout * 1000);
};

YappsWidgets.getCalltouchSessionId = function () {
    let ctObjName = window.CalltouchDataObject || 'ct';
    let ctObj = window[ctObjName];
    if (ctObj && Array.isArray(ctObj.counters) && ctObj.counters[0]) {
        let dynamicSession = window['call_value_' + ctObj.counters[0]];
        if (dynamicSession) return dynamicSession;
    }
    if (window.call_value) return window.call_value;
    if (YappsWidgets.ct_s && window['call_value_' + YappsWidgets.ct_s]) {
        return window['call_value_' + YappsWidgets.ct_s];
    }
    return undefined;
};

YappsWidgets.resetForm = function (Form) {
    setTimeout(() => {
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
            if (YappsWidgets.term_checked) {
                jQuery(this).addClass('checked');
            } else {
                jQuery(this).removeClass('checked');
            }
        });
        jQuery(Form).find('.yapps-widget-form-terms-text').removeClass('error');
        jQuery(Form).find('.yapps-widget-success').css({display: 'none'});
        jQuery(Form).find('.yapps-widget-error').css({display: 'none'});
    }, YappsWidgets.form_timeout * 1000);

    setTimeout(() => {
        YappsWidgets.closeWidgets();
    }, 5000);
};

jQuery(".yapps-widgets-buttons-item").click(function () {
    if (jQuery(this).data('type') == 'widget') {
        YappsWidgets.openWidget(jQuery(this).data('action'));
        YappsWidgets.clearAutoPopups();
    }
    if (jQuery(this).data('type') == 'link') {
        YappsWidgets.closeWidgets();
        YappsWidgets.scheduleAutoPopups();
        window.open(jQuery(this).data('action'), '_blank');
    }
    return false;
});

jQuery(document).mouseup(function (e) {
    var el = jQuery('.yapps-widget');
    if (jQuery('.yapps-widgets-container').is(':visible') && !el.is(e.target) && el.has(e.target).length === 0) {
        YappsWidgets.closeWidgets();
        YappsWidgets.scheduleAutoPopups();
    }
});

jQuery(".yapps-widget-close").click(function () {
    YappsWidgets.closeWidgets();
    YappsWidgets.scheduleAutoPopups();
});

jQuery(".yapps-widget-form-terms").click(function () {
    jQuery(this).find('.yapps-widget-form-terms-check').toggleClass('checked');
});

jQuery(".yapps-widget-form-time-toggle-item").click(function () {
    jQuery('.yapps-widget-form-time-toggle-item').removeClass('active');
    jQuery(this).addClass('active');
    let formEl = jQuery(this).closest('.yapps-widget-form');
    if (jQuery(this).data('action') == 'later') {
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
    let formEl = jQuery('.yapps-widget[data-widget-type="cb"]');
    formEl.find('input[name="yapps-widget-form-time"]').val(
        formEl.find('select[name="yapps-widget-form-time-hour"]').val() + ':' + formEl.find('select[name="yapps-widget-form-time-minuts"]').val()
    );
});

let day, hour, minuts, seconds;
day = Number(jQuery('[data-timer="d"]').data('value'));
hour = Number(jQuery('[data-timer="h"]').data('value'));
minuts = Number(jQuery('[data-timer="m"]').data('value'));
seconds = Number(jQuery('[data-timer="s"]').data('value'));

let timer = setInterval(() => {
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

jQuery(document).on('click', '[role="YappsSendWidgetForm"]', function () {
    let SendData = {};
    let Flag = true;
    let Form = jQuery(this).parent();
    jQuery(Form).find('input').each(function () {
        jQuery(this).removeClass('error');
        SendData[jQuery(this).attr('name')] = jQuery(this).val();
        if (!SendData[jQuery(this).attr('name')]) {
            jQuery(this).addClass('error');
            Flag = false;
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
    if (Flag) {
        jQuery(Form).find('.yapps-widget-cover').css({display: 'flex'});
        SendData.Id = jQuery(Form).data('widget');
        SendData.AppName = 'Widgets3';
        SendData.EventName = jQuery(Form).parent().data('event-name');
        SendData.Source = location.href;
        SendData.CT_site_id = YappsWidgets.ct_id;
        SendData.CT_subject = 'Форма виджета ' + SendData.EventName;
        SendData.CT_sessionId = YappsWidgets.getCalltouchSessionId();
        SendData.CT_fio = SendData['yapps-widget-form-name'];
        SendData.CT_phoneNumber = SendData['yapps-widget-form-phone'].replace(/[^\d;]/g, '');
        SendData.CT_requestUrl = location.href;
        SendData.CT_api_url = 'https://api.calltouch.ru/calls-service/RestAPI/requests/' + YappsWidgets.ct_id + '/register/';
        jQuery.ajax({
            type: 'POST',
            crossDomain: true,
            url: YappsWidgets.api_url,
            data: SendData,
            success: function (data) {
                let parsed = null;
                try {
                    parsed = (typeof data === 'string') ? JSON.parse(data) : data;
                } catch (e) {}

                jQuery(Form).find('.yapps-widget-cover').css({display: 'none'});
                if (parsed && parsed.status == 'success') {
                    jQuery(Form).find('.yapps-widget-success').css({display: 'flex'});
                } else {
                    jQuery(Form).find('.yapps-widget-error').css({display: 'flex'});
                }

                if (YappsWidgets.ya_id && typeof window.ym === 'function') {
                    try {
                        window.ym(YappsWidgets.ya_id, 'reachGoal', jQuery(Form).data('goal'));
                    } catch (e) {}
                }

                if (YappsWidgets.ct_id) {
                    let ct_data = {
                        fio: SendData['yapps-widget-form-name'],
                        phoneNumber: SendData['yapps-widget-form-phone'].replace(/[^\d;]/g, ''),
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

                YappsWidgets.resetForm(Form);
            },
            error: function () {
                jQuery(Form).find('.yapps-widget-cover').css({display: 'none'});
                jQuery(Form).find('.yapps-widget-error').css({display: 'flex'});
                YappsWidgets.resetForm(Form);
            }
        });
    }
});

YappsWidgets.scheduleAutoPopups();

setTimeout(() => {
    setInterval(() => {
        jQuery('.yapps-widgets-buttons-item[data-action="cb"]').addClass('show');
        setTimeout(() => {
            jQuery('.yapps-widgets-buttons-item[data-action="cb"]').removeClass('show');
        }, 3000);
    }, 15000);
}, 15000);
