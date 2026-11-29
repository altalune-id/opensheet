(function () {
	'use strict';

	if (window.__altBulkSelect) return;
	window.__altBulkSelect = 1;

	var boxes = function (form) {
		return form.querySelectorAll('[data-bulk-group="unpublished"] input[name="tab"]');
	};

	document.addEventListener('change', function (e) {
		var el = e.target instanceof Element ? e.target : null;
		if (!el) return;
		var form = el.closest('[data-bulk-form]');
		if (!form) return;
		var all = form.querySelector('[data-bulk-select-all]');
		if (!all) return;
		var list = boxes(form);
		if (el === all) {
			list.forEach(function (box) { box.checked = all.checked; });
			all.indeterminate = false;
			return;
		}
		if (el.name !== 'tab') return;
		var ticked = 0;
		list.forEach(function (box) { if (box.checked) ticked++; });
		all.checked = ticked > 0 && ticked === list.length;
		all.indeterminate = ticked > 0 && ticked < list.length;
	});
})();
