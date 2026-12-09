const test = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs');
const vm = require('node:vm');
const path = require('node:path');

function harness() {
  const elements = new Map(), requests = [], timers = new Map();
  let nextTimer = 0;
  class Element {
    constructor(key) { this.key = key; this.handlers = {}; this.popoverActive = false; }
    on(type, selector, fn) { if (typeof selector === 'function') fn = selector; (this.handlers[type] ||= []).push(fn); return this; }
    off(type) { delete this.handlers[type]; return this; }
    click(fn) { return this.on('click', fn); }
    trigger(type) { for (const [name, handlers] of Object.entries(this.handlers)) if (name.split('.')[0] === type) for (const handler of handlers) handler({delegateTarget:this}); }
    modal() { return this; }
    find() { return this; }
    html() { return this; }
    attr() { return this; }
    popover(arg) { this.popoverActive = arg !== 'destroy'; return this; }
    data() { return this.popoverActive; }
    val(value) { return value === undefined ? '' : this; }
  }
  function $(key) { if (key instanceof Element) return key; if (!elements.has(key)) elements.set(key,new Element(key)); return elements.get(key); }
  $.ajax = (...args) => { const req={args, abort(){ this.aborted=true; }}; requests.push(req); return req; };
  $.getJSON = () => ({done(fn){ fn({}); return this; }, fail(){ return this; }});
  const watches = new Set(); let nextWatch = 0;
  const context = { $, alert(){}, console, setCookie(){}, deleteCookie(){}, navigator:{geolocation:{
    watchPosition(){ const id=nextWatch++; watches.add(id); return id; },
    clearWatch(id){ watches.delete(id); }
  }}, window:{setTimeout(fn){const id=++nextTimer;timers.set(id,fn);return id;},clearTimeout(id){timers.delete(id);}} };
  vm.createContext(context);
  function load(file, name) {
    const source=fs.readFileSync(path.join(__dirname,'..','src','js','modules',file),'utf8')
      .replace(/^import .*;\s*$/gm,'').replace('export class ','class ')
      .replace(/^export \{[^}]+\};?\s*$/gm,'') + `\nglobalThis.${name}=${name};`;
    vm.runInContext(source,context);
    return context[name];
  }
  return { $, requests, timers, watches, load, Element };
}

test('delete confirmation only handles the currently selected message', () => {
  const h=harness(), Viewer=h.load('viewer/index.js','Viewer');
  const v=new Viewer({});v.view=h.$('#view');v.confirmDelete=h.$('#confirm');
  v._deleteMessage('in','FIRST');v._deleteMessage('in','SECOND');v.confirmDelete.trigger('click');
  assert.deepEqual(h.requests.map(r=>r.args[0]),['/api/mailbox/in/SECOND']);
});

test('cancelled in-flight form polls cannot restart', () => {
  const h=harness(), Composer=h.load('composer/index.js','Composer');
  const c=new Composer('N0CALL');c.startPolling();const request=h.requests[0];
  c._forgetPolling();request.args[0].error();
  assert.equal(request.aborted,true);assert.equal(h.timers.size,0);
});

test('form polling uses the key returned to the form', () => {
  const h=harness(), Composer=h.load('composer/index.js','Composer');
  const c=new Composer('N0CALL'), key=c.startPolling();
  assert.equal(h.requests[0].args[0].url, `/api/form?forminstance=${encodeURIComponent(key)}`);
  c._forgetPolling();
  assert.equal(c.formInstanceKey, undefined);
});

test('reinitializing the form catalog does not add handlers', () => {
  const h=harness(), Catalog=h.load('form-catalog/index.js','FormCatalog');
  const catalog=new Catalog({});catalog._initFormSelect=()=>{};catalog.init();catalog.init();
  assert.equal(h.$('#updateFormsButton').handlers.click.length,1);
  assert.equal(h.$('#formSearchInput').handlers.input.length,1);
  assert.equal(h.$('#clearSearchButton').handlers.click.length,1);
});

test('late GPS errors do not start watches and watch id zero is cleared', () => {
  const h=harness(), Geolocation=h.load('geolocation/index.js','Geolocation');
  const geo=new Geolocation({});geo.onModalShown();const first=h.requests[0];geo.onModalHidden();first.args[0].error();
  assert.equal(h.watches.size,0);
  geo.onModalShown();h.requests[1].args[0].error();assert.equal(h.watches.has(0),true);
  geo.onModalHidden();assert.equal(h.watches.size,0);
});

test('tracked prediction popovers are destroyed and released', () => {
  const h=harness(), PredictionPopover=h.load('connect-modal/prediction-popover.js','PredictionPopover');
  const popover=new PredictionPopover(), element=new h.Element('row');
  popover.attach(element,{SNR:12});assert.equal(popover.activePopovers.length,1);
  popover.destroyAll();assert.equal(popover.activePopovers.length,0);assert.equal(element.popoverActive,false);
});
