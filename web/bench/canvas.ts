import {
  Application,
  BlurFilter,
  Container,
  FillGradient,
  Graphics,
  Rectangle,
  RenderTexture,
  Sprite,
  Texture,
  type WebGLRenderer,
} from 'pixi.js';

type Card = {
  root: Container;
  glow: Sprite;
  blur: Sprite;
  shine: Sprite;
  base: DOMRect;
  phase: number;
  speed: number;
};

const radius = 18;

// draw puts the cards of the HTML grid on one Pixi canvas under it, following the grid by ResizeObserver. It says the
// renderer Pixi chose and gives still, what the cards show now and how many frames moved them.
export async function draw(grid: HTMLElement, cells: HTMLElement[], accents: string[]) {
  const app = new Application();
  await app.init({ preference: 'webgpu', resizeTo: window, background: '#10131f', antialias: true, resolution: devicePixelRatio, autoDensity: true });
  app.canvas.dataset.benchCanvas = '';
  document.body.prepend(app.canvas);

  // The backdrop the glass blurs: three soft blobs rendered once into a texture of the screen.
  const blobs = new Container();
  for (const [x, y, r, color] of [
    [0.2, 0.25, 0.3, 0xff4f9a],
    [0.75, 0.3, 0.28, 0x38c6ff],
    [0.45, 0.8, 0.32, 0x8a5cff],
  ]) {
    blobs.addChild(new Graphics().circle(x * innerWidth, y * innerHeight, r * Math.min(innerWidth, innerHeight)).fill(color));
  }
  blobs.filters = [new BlurFilter({ strength: 120, quality: 4 })];
  const backdrop = RenderTexture.create({ width: innerWidth, height: innerHeight });
  app.renderer.render({ container: blobs, target: backdrop });
  app.stage.addChild(new Sprite(backdrop));

  const layer = new Container();
  app.stage.addChild(layer);
  const blur = new BlurFilter({ strength: 14, quality: 3 });
  // ?blur=baked blurs the still backdrop once and lets each card sample it, instead of a blur pass a card each frame.
  const baked = new URLSearchParams(location.search).get('blur') === 'baked';
  const glass = baked ? RenderTexture.create({ width: innerWidth, height: innerHeight }) : backdrop;
  if (baked) {
    const once = new Sprite(backdrop);
    once.filters = [blur];
    app.renderer.render({ container: once, target: glass });
  }
  const shineFill = new FillGradient({
    type: 'linear',
    start: { x: 0, y: 0 },
    end: { x: 1, y: 0 },
    colorStops: [
      { offset: 0, color: 'rgba(255,255,255,0)' },
      { offset: 0.5, color: 'rgba(255,255,255,0.35)' },
      { offset: 1, color: 'rgba(255,255,255,0)' },
    ],
  });
  let cards: Card[] = [];

  // build makes the cards again at the places of the grid's cells.
  const build = () => {
    layer.removeChildren().forEach((c) => c.destroy({ children: true }));
    const rects = cells.map((c) => c.getBoundingClientRect());
    const { width: w, height: h } = rects[0];
    const glowShape = new Graphics().roundRect(40, 40, w, h, radius).fill(0xffffff);
    glowShape.filters = [new BlurFilter({ strength: 22, quality: 3 })];
    const glowTex = app.renderer.generateTexture({ target: new Container({ children: [new Graphics().rect(0, 0, w + 80, h + 80).fill({ color: 0, alpha: 0 }), glowShape] }) });
    const shineTex = app.renderer.generateTexture(new Graphics().rect(0, 0, w * 0.5, h * 2).fill(shineFill));
    cards = rects.map((base, i) => {
      const root = new Container();
      const glow = new Sprite({ texture: glowTex, tint: accents[i % accents.length], x: -40, y: -40 });
      const body = new Container();
      const mask = new Graphics().roundRect(0, 0, w, h, radius).fill(0xffffff);
      const blurred = new Sprite(new Texture({ source: glass.source, frame: new Rectangle(base.x, base.y, w, h) }));
      if (!baked) blurred.filters = [blur];
      const shine = new Sprite({ texture: shineTex, rotation: 0.35, y: -h * 0.4 });
      body.addChild(blurred, new Graphics().roundRect(0, 0, w, h, radius).fill({ color: 0xffffff, alpha: 0.14 }), shine, mask);
      body.mask = mask;
      root.addChild(glow, body, new Graphics().roundRect(0, 0, w, h, radius).stroke({ width: 1, color: 0xffffff, alpha: 0.35 }));
      root.position.set(base.x, base.y);
      layer.addChild(root);
      return { root, glow, blur: blurred, shine, base, phase: (i * 0.37) % 3, speed: 2.2 + (i % 5) * 0.3 };
    });
  };
  // Under reduced motion the engine runs without constant motion: the frame stands still, drawn again on a change.
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  let moved = 0;
  const pace = () => (reduced.matches ? app.ticker.stop() : app.ticker.start());
  reduced.addEventListener('change', pace);
  new ResizeObserver(() => {
    build();
    app.render();
  }).observe(grid);

  // Each frame: the card floats, its glow breathes, its reflection sweeps, and its glass blurs what lies under it now.
  app.ticker.add(() => {
    moved++;
    const t = performance.now() / 1000;
    for (const c of cards) {
      const dy = Math.sin(((t + c.phase) / c.speed) * Math.PI) * 6;
      c.root.y = c.base.y + dy;
      c.glow.alpha = 0.45 + 0.4 * Math.sin((t + c.phase) * 1.3);
      c.shine.x = (((t + c.phase) / 3.2) % 1) * c.base.width * 2.2 - c.base.width * 0.8;
      const f = c.blur.texture.frame;
      f.y = Math.max(0, Math.min(backdrop.height - f.height, c.base.y + dy));
      c.blur.texture.updateUvs();
    }
  });

  pace();

  const still = () => JSON.stringify({ moved, cards: cards.map((c) => [c.root.y, c.glow.alpha, c.shine.x]) });
  const gl = app.renderer.name === 'webgpu' ? 0 : (app.renderer as WebGLRenderer).context.webGLVersion;
  return { renderer: gl === 0 ? 'WebGPU' : `WebGL${gl}`, still };
}
