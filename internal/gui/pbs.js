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

    // The symbol of the menu entry and the header button is the logo of the page (the interface's icon font does not know every
    // Font Awesome glyph, a missing one shows as a filled square). It is loaded from the page's own address.
    function addStyle() {
        if (document.getElementById('ugreen-nas-control-style')) { return; }
        var st = document.createElement('style');
        st.id = 'ugreen-nas-control-style';
        st.textContent = '.ugreen-nas-icon{background:url(' + src() + 'logo.svg) no-repeat center / 15px 15px !important;}' +
            '.ugreen-nas-icon:before{content:none !important;}';
        document.head.appendChild(st);
    }

    function frame(view) {
        return { xtype: 'component', autoEl: { tag: 'iframe', src: src() + (view ? '#' + view : ''), style: 'border:0;width:100%;height:100%' } };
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

    function openWindow(view) {
        Ext.create('Ext.window.Window', {
            title: TITLE,
            width: Math.min(1100, window.innerWidth - 40),
            height: Math.min(820, window.innerHeight - 40),
            modal: true,
            maximizable: true,
            layout: 'fit',
            items: [frame(typeof view === 'string' ? view : '')],
        }).show();
    }

    // The page is open when the address names it (#ugreenNasControl) or the entry was clicked, but the panel is not in the content area:
    // after a reload the interface checks the route before the entry exists, drops it, and a click on the same address does nothing.
    // The route is then forced once more.
    function showPage(clicked) {
        var name = (window.location.hash || '').replace(/^#/, '').split(':')[0];
        if (!clicked && name !== PATH) { return; }
        var main = Ext.ComponentQuery.query('mainview')[0];
        if (!main || main.down(PATH)) { return; }
        var ctrl = main.getController && main.getController();
        if (ctrl && ctrl.redirectTo) { ctrl.redirectTo(PATH, true); }
    }

    // A menu entry in the navigation tree, when the tree is there (after the login).
    function addNavigation() {
        var tree = Ext.ComponentQuery.query('navigationtree')[0];
        var store = tree && tree.getStore && tree.getStore();
        var root = store && store.getRoot && store.getRoot();
        if (!root || !root.appendChild) { return false; }
        if (root.findChild && root.findChild('path', PATH, true)) { return true; }
        root.appendChild({ text: TITLE, iconCls: 'fa fa-fw ugreen-nas-icon', path: PATH, leaf: true });
        tree.on('itemclick', function (view, rec) {
            if (rec && rec.get && rec.get('path') === PATH) { setTimeout(function () { showPage(true); }, 50); }
        });
        showPage(false);
        return true;
    }

    // A button with the logo and the name in the header at the top right, next to the other buttons (documentation, tasks, user menu): it is
    // put in front of the first button of the header and takes its style and size. Opens the page in a window.
    function addHeaderButton() {
        var north = Ext.ComponentQuery.query('container[region=north]')[0];
        if (!north) { return false; }
        if (north.down('#ugreenNasControlButton')) { return true; }
        var first = north.down('button');
        var owner = first ? first.ownerCt : north;
        if (!owner || !owner.insert) { return false; }
        var at = first ? owner.items.indexOf(first) : owner.items.length;
        var cfg = {
            xtype: 'button',
            itemId: 'ugreenNasControlButton',
            iconCls: 'ugreen-nas-icon',
            text: TITLE,
            tooltip: TITLE,
            handler: openWindow,
        };
        // Look like the buttons next to it: same style, size and spacing as the first one of the header.
        if (first) {
            ['ui', 'scale', 'cls', 'margin', 'height', 'iconAlign'].forEach(function (k) {
                if (first[k] !== undefined && first[k] !== null) { cfg[k] = first[k]; }
            });
        }
        owner.insert(at < 0 ? owner.items.length : at, cfg);
        return true;
    }

    // Where the header cannot take a button, a small button at the bottom left stays as the way in.
    function addCornerButton() {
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

    // A tile on the dashboard: a frame on the small page of the service (widget.html). The page asks for its height and for a link to be opened.
    function addWidget() {
        var dash = Ext.ComponentQuery.query('pbsDashboard')[0];
        if (!dash || dash.down('#ugreenNasWidget')) { return; }
        dash.add({
            xtype: 'panel',
            itemId: 'ugreenNasWidget',
            title: TITLE,
            iconCls: 'ugreen-nas-icon',
            // as wide as the other tiles of the dashboard (their column width); the page lays its content out for that width
            columnWidth: 0.49,
            height: 360,
            bodyPadding: 0,
            layout: 'fit',
            tools: [{ type: 'gear', tooltip: TITLE, handler: function () { openWindow(); } }],
            items: [{ xtype: 'component', autoEl: { tag: 'iframe', scrolling: 'no', src: src() + 'widget.html', style: 'border:0;width:100%;height:100%;overflow:hidden' } }],
        });
    }

    window.addEventListener('message', function (e) {
        if (e.origin !== 'https://' + window.location.hostname + ':' + PORT || !e.data) { return; }
        if (e.data.type === 'ugreen-nas-open') { openWindow(String(e.data.view || '')); }
        var w = Ext.ComponentQuery.query('#ugreenNasWidget')[0];
        if (!w) { return; }
        if (e.data.type === 'ugreen-nas-height' && e.data.height > 0) {
            // the frame is as high as its content: the panel is that plus its header
            var head = w.getHeader && w.getHeader();
            w.setHeight(Math.min(700, Math.round(e.data.height) + (head ? head.getHeight() : 28) + 2));
        }
        if (e.data.type === 'ugreen-nas-state') {
            // like the tile of the Unraid dashboard: the header carries the essentials
            w.setTitle(TITLE + (e.data.text ? ' <span style="opacity:.7;font-weight:normal">' + Ext.String.htmlEncode(String(e.data.text)) + '</span>' : ''));
        }
    });

    // Defined at once, not only by the timer: the route of a reloaded page is checked right at the start.
    try { define(); } catch (e) { /* the timer tries again */ }

    setInterval(function () {
        try { if (define()) { addWidget(); } } catch (e) { if (window.console) { console.warn('ugreen-nas-control-proxmox:', e); } }
    }, 1500);

    var done = false;
    var timer = setInterval(function () {
        try {
            if (done) { clearInterval(timer); return; }
            if (!define()) { return; }
            addStyle();
            // The navigation tree exists only after the login; wait for it.
            if (addNavigation()) {
                done = true;
                if (!addHeaderButton()) { addCornerButton(); }
                clearInterval(timer);
            }
        } catch (e) {
            if (window.console) { console.warn('ugreen-nas-control-proxmox:', e); }
        }
    }, 500);
})();
/* END ugreen-nas-control-proxmox */
