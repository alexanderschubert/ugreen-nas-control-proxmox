'use strict';
// Case fronts that the Unraid plugin does not draw: its drawing code needs bays, and a box without bays has none. The DXP480T Plus is
// all flash: a flat block with a door over the M.2 slots on the left and the power button on the right (after a photo of the front); the
// door carries the model name where the photo has UGREEN's slogan. (The plugin has a drawing of its own for this box, class unc-f480, which this one replaces: the classes here are named x480.)
// window.UncExtra.front(hw) is the markup of the front of any model, or '' where there is no drawing.
(function () {
  const STYLE = `
.unc-x480 { display: block; flex: none; width: 100%; max-width: 520px; margin: 0 auto; padding-bottom: 12px; }
.unc-x480 .x480-cq { display: block; width: 100%; container-type: inline-size; }
/* The height comes from a padding, not aspect-ratio: inside a container query box the latter is sized wrong by the flex parent. */
.unc-x480 .x480-body { position: relative; height: 0; padding-bottom: 29.07%; border-radius: 3cqi 3cqi 2cqi 2cqi; background: linear-gradient(180deg, #6a6d80 0%, #565a6d 38%, #484b5d 100%);
  box-shadow: inset 0 1px 0 rgba(255,255,255,.3), inset 0 -2px 5px rgba(0,0,0,.25), 0 10px 22px rgba(0,0,0,.35); }
.unc-x480 .x480-foot { position: absolute; bottom: -2.4cqi; width: 5.5%; height: 2.4cqi; border-radius: 0 0 1cqi 1cqi; background: #16171a; }
.unc-x480 .x480-foot.l { left: 6%; } .unc-x480 .x480-foot.r { right: 6%; }
.unc-x480 .x480-panel { position: absolute; left: 6.4%; right: 5.8%; top: 40%; bottom: 1%; border-radius: 1.8cqi 1.8cqi 1.4cqi 1.4cqi; background: #111214; box-shadow: inset 0 1px 0 rgba(255,255,255,.07); }
.unc-x480 .x480-door { position: absolute; left: 8.1%; width: 66.9%; top: 44%; height: 54.5%; border-radius: 1cqi; display: flex; align-items: center; justify-content: center;
  background: linear-gradient(180deg, #8f939e 0%, #7d818c 100%); box-shadow: inset 0 0 0 1px rgba(255,255,255,.14), inset 0 -3px 6px rgba(0,0,0,.14); }
.unc-x480 .x480-door span { font: 600 2.8cqi/1 system-ui, sans-serif; letter-spacing: .08em; color: #353842; white-space: nowrap; }
.unc-x480 .x480-btn { position: absolute; left: 81%; width: 11.4%; top: 45.5%; height: 23.8%; border-radius: 1.5cqi; background: linear-gradient(180deg, #202226, #0e0f11);
  box-shadow: inset 0 0 0 1px #3b3e44, 0 1px 0 rgba(255,255,255,.06); }
.unc-x480 .x480-btn .unc-pled { position: absolute; left: 50%; top: 50%; width: auto; height: 56%; aspect-ratio: 1; transform: translate(-50%, -50%); border-radius: 50%; background: #e9edf1; }
.unc-x480 .x480-btn .unc-pled::after { content: ""; position: absolute; inset: 15%; border-radius: 50%; background: #0e0f11; }`;
  let styled = false;
  function frontX480(hw) {
    if (!styled) { styled = true; const st = document.createElement('style'); st.textContent = STYLE; document.head.appendChild(st); }
    const name = String(hw.model).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]);
    return `<div class="unc-x480" role="img" aria-label="${name}, Vorderseite"><div class="x480-cq"><div class="x480-body"><span class="x480-foot l"></span><span class="x480-foot r"></span>`
      + `<div class="x480-panel"></div><div class="x480-door"><span>${name}</span></div>`
      + `<div class="x480-btn"><span class="unc-pled power"></span></div></div></div></div>`;
  }
  window.UncExtra = {
    front(hw) {
      if (!hw) return '';
      if (hw.bays && hw.bays.length) return window.UncUI.frontHtml(hw);
      return /^DXP480T/.test(hw.model || '') ? frontX480(hw) : '';
    },
  };
})();
