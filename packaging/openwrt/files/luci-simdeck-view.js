'use strict';
'require view';

return view.extend({
	render: function() {
		var host = window.location.hostname || '192.168.77.1';
		var url = window.location.protocol + '//' + host + ':8090/';
		return E('div', { 'style': 'width:100%;height:calc(100vh - 110px);min-height:640px;' }, [
			E('div', { 'style': 'margin-bottom:8px;display:flex;justify-content:space-between;align-items:center;' }, [
				E('strong', {}, 'SimDeck — Pure-Go SGP.22 eSIM & Cellular Link Telemetry'),
				E('a', { 'class': 'btn cbi-button-action', 'href': url, 'target': '_blank', 'rel': 'noopener' }, 'Open Fullscreen ↗')
			]),
			E('iframe', {
				'src': url,
				'style': 'width:100%;height:calc(100% - 40px);border:1px solid #222;border-radius:10px;background:#05070b;'
			})
		]);
	},
	handleSaveApply: null,
	handleSave: null,
	handleReset: null
});
