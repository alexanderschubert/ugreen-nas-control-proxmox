/* BEGIN ugreen-nas-control-proxmox */
/* Added by ugreen-nas-proxmox -gui-install. Shows the UGREEN NAS Control page inside this web interface (Proxmox VE).
   Remove with ugreen-nas-proxmox -gui-remove. */
(function () {
    'use strict';
    var PORT = 8444;
    var TITLE = 'UGREEN NAS Control';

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

    // A button with the logo and the name in the header at the top right, next to the other buttons (documentation, tasks, user menu): it is
    // put in front of the first button of the header and takes its style and size. Opens the page in a window.
    function addHeaderButton() {
        var north = Ext.ComponentQuery.query('container[region=north]')[0];
        if (!north) { return false; }
        if (north.down('#ugreenNasControlButton')) { return true; }
        // Only a button that is drawn, visible and has a width shows where the header's buttons are: the interface also holds buttons that are
        // never seen. On VE 9.3.1 "UI neu laden" comes first, counts as drawn and visible and has no width; the first real one is "Dokumentation".
        var first = north.query('button').filter(function (b) { return b.rendered && b.isVisible() && b.getWidth() > 0; })[0];
        if (!first) { return false; }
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

    // A tile on the summary of the data centre (pveDcSummary, a column layout whose parts are 0.5 wide): a frame on the small page of the
    // service (widget.html). The page asks for its height and for a link to be opened. The summary is built again whenever it is opened.
    function addWidget() {
        var sum = Ext.ComponentQuery.query('pveDcSummary')[0];
        if (!sum || sum.down('#ugreenNasWidget')) { return; }
        sum.add({
            xtype: 'panel',
            itemId: 'ugreenNasWidget',
            title: TITLE,
            iconCls: 'ugreen-nas-icon',
            columnWidth: 0.5,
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
            w.setTitle(TITLE + (e.data.text ? ' <span style="opacity:.7;font-weight:normal">' + Ext.String.htmlEncode(String(e.data.text)) + '</span>' : ''));
        }
    });

    setInterval(function () {
        try { if (typeof Ext !== 'undefined' && Ext.ComponentQuery) { addWidget(); } } catch (e) { if (window.console) { console.info('ugreen-nas-control-proxmox: tile failed', e); } }
    }, 1500);

    // The header exists once the login is done. The header button counts only once it is drawn; one that is not drawn is taken out again.
    // If there is no drawn header button within 20 seconds, the small button at the bottom left is the way in, whatever went wrong before.
    var tries = 0;
    function log(msg, e) { if (window.console) { console.info('ugreen-nas-control-proxmox: ' + msg, e || ''); } }
    var timer = setInterval(function () {
        tries++;
        var drawn = false;
        try {
            if (typeof Ext !== 'undefined' && Ext.ComponentQuery) {
                addStyle();
                var hb = Ext.ComponentQuery.query('#ugreenNasControlButton')[0];
                drawn = !!(hb && hb.rendered && hb.isVisible());
                if (!drawn && hb && tries > 6) { hb.destroy(); hb = null; }
                if (!drawn && !hb) { addHeaderButton(); }
                if (tries === 8) {
                    var north = Ext.ComponentQuery.query('container[region=north]');
                    log('header: ' + north.length + ' north container(s), ' + (north[0] ? north[0].query('button').length : 0) + ' button(s), button drawn: ' + drawn);
                }
            }
        } catch (e) {
            log('header button failed', e);
        }
        if (drawn) { clearInterval(timer); return; }
        if (tries > 40) {
            clearInterval(timer);
            try {
                var late = Ext.ComponentQuery.query('#ugreenNasControlButton')[0];
                if (late) { late.destroy(); }
            } catch (e) { /* the corner button does not need it */ }
            addCornerButton();
            log('no header button could be drawn; the button at the bottom left is the way in');
        }
    }, 500);
})();
/* END ugreen-nas-control-proxmox */
