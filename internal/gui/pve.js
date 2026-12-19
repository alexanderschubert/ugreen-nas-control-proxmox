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
    // Font Awesome glyph, a missing one shows as a filled square). Proxmox VE only lets a page load images from its own address and from data: URLs,
    // so the logo is part of this block as a data: URL (put in by ugreen-nas-proxmox) and not loaded from port 8444.
    var LOGO = '__UGREEN_LOGO_DATA_URL__';
    function addStyle() {
        if (document.getElementById('ugreen-nas-control-style')) { return; }
        var st = document.createElement('style');
        st.id = 'ugreen-nas-control-style';
        st.textContent = '.ugreen-nas-icon{background:url("' + LOGO + '") no-repeat center / 15px 15px !important;}' +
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
