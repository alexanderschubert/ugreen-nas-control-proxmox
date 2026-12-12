/* BEGIN ugreen-nas-control-proxmox */
/* Added by ugreen-nas-proxmox -gui-install. Shows the UGREEN NAS Control page inside this web interface.
   Remove with ugreen-nas-proxmox -gui-remove. */
(function () {
    'use strict';
    var PORT = 8444;
    var TITLE = 'UGREEN NAS Control';
    var PATH = 'ugreenNasControl';

    function src() {
        return 'https://' + window.location.hostname + ':' + PORT + '/';
    }

    function frame() {
        return { xtype: 'component', autoEl: { tag: 'iframe', src: src(), style: 'border:0;width:100%;height:100%' } };
    }

    function define() {
        if (typeof Ext === 'undefined' || !Ext.define || !Ext.ClassManager) { return false; }
        if (Ext.ClassManager.get('UgreenNasControl.Panel')) { return true; }
        Ext.define('UgreenNasControl.Panel', {
            extend: 'Ext.panel.Panel',
            alias: 'widget.' + PATH,
            title: TITLE,
            layout: 'fit',
            border: false,
            items: [frame()],
        });
        return true;
    }

    function openWindow() {
        Ext.create('Ext.window.Window', {
            title: TITLE,
            width: Math.min(1100, window.innerWidth - 40),
            height: Math.min(820, window.innerHeight - 40),
            modal: true,
            maximizable: true,
            layout: 'fit',
            items: [frame()],
        }).show();
    }

    // A menu entry in the navigation tree, when the tree is there (after the login).
    function addNavigation() {
        var tree = Ext.ComponentQuery.query('navigationtree')[0];
        var store = tree && tree.getStore && tree.getStore();
        var root = store && store.getRoot && store.getRoot();
        if (!root || !root.appendChild) { return false; }
        if (root.findChild && root.findChild('path', PATH, true)) { return true; }
        root.appendChild({ text: TITLE, iconCls: 'fa fa-microchip', path: PATH, leaf: true });
        return true;
    }

    // A small button that opens the page in a window, so it is reachable even where the tree entry does not work.
    function addButton() {
        if (document.getElementById('ugreen-nas-control-button')) { return; }
        var b = document.createElement('div');
        b.id = 'ugreen-nas-control-button';
        b.textContent = TITLE;
        b.setAttribute('role', 'button');
        b.setAttribute('tabindex', '0');
        b.style.cssText = 'position:fixed;left:8px;bottom:8px;z-index:99999;padding:4px 10px;border-radius:3px;' +
            'background:#2f7fd1;color:#fff;font:12px sans-serif;cursor:pointer;opacity:.9';
        b.onclick = openWindow;
        b.onkeydown = function (e) { if (e.key === 'Enter' || e.key === ' ') { openWindow(); } };
        document.body.appendChild(b);
    }

    var done = false;
    var timer = setInterval(function () {
        try {
            if (done) { clearInterval(timer); return; }
            if (!define()) { return; }
            // The navigation tree exists only after the login; wait for it.
            if (addNavigation()) {
                done = true;
                addButton();
                clearInterval(timer);
            }
        } catch (e) {
            if (window.console) { console.warn('ugreen-nas-control-proxmox:', e); }
        }
    }, 500);
})();
/* END ugreen-nas-control-proxmox */
