import { animate } from 'motion';
import { boards, type Side, type Idea } from './examples';
import { particleField } from './particles';

const directions = { left: [-1, 0], right: [1, 0], up: [0, -1], down: [0, 1] };
type Box = { x: number; y: number; w: number; h: number };

// Use the project's ports while they face the other node. When a node crosses
// its neighbour, choose a facing side again. Spread shared ports along the side.
function port(a: Box, b: Box, preferred?: Side): Side {
  const dx = b.x - a.x;
  const dy = b.y - a.y;
  if (preferred) {
    const [x, y] = directions[preferred];
    if (x * dx + y * dy > 0) return preferred;
  }
  if (Math.abs(dx) - a.w - b.w > Math.abs(dy) - a.h - b.h) return dx > 0 ? 'right' : 'left';
  return dy > 0 ? 'down' : 'up';
}

function drawLinks(ctx: CanvasRenderingContext2D, boxes: Box[], board: typeof boards[number], size: number) {
  const counts = new Map<string, number>();
  function reserve(index: number, other: number, side?: Side) {
    const box = boxes[index];
    const face = port(box, boxes[other], side);
    const key = index + face;
    const order = counts.get(key) ?? 0;
    counts.set(key, order + 1);
    return () => {
      const [dx, dy] = directions[face];
      const shift = ((order + .5) / counts.get(key)! - .5) * 1.3;
      const x = box.x + dx * (box.w + 2) + dy * shift * box.w;
      const y = box.y + dy * (box.h + 2) - dx * shift * box.h;
      return { x, y, dx, dy };
    };
  }
  const paths = board.edges.map(({ from, to, source, target }) => ({
    start: reserve(from, to, source), end: reserve(to, from, target), color: board.nodes[from].color,
  }));
  return paths.map(({ start, end, color }) => {
    const a = start();
    const b = end();
    const length = Math.hypot(a.x - b.x, a.y - b.y);
    const bend = Math.max(9, length * .41);
    const points = [a.x, a.y, a.x + a.dx * bend, a.y + a.dy * bend,
      b.x + b.dx * bend, b.y + b.dy * bend, b.x, b.y];
    ctx.beginPath();
    ctx.moveTo(a.x, a.y);
    ctx.bezierCurveTo(points[2], points[3], points[4], points[5], b.x, b.y);
    ctx.strokeStyle = color;
    ctx.lineWidth = 1.5;
    ctx.stroke();
    ctx.save();
    ctx.translate(b.x, b.y);
    ctx.rotate(Math.atan2(b.dy, b.dx));
    ctx.beginPath();
    ctx.moveTo(0, 0);
    ctx.lineTo(size, -size * .45);
    ctx.lineTo(size, size * .45);
    ctx.closePath();
    ctx.fillStyle = color;
    ctx.fill();
    ctx.restore();
    return { points, color };
  });
}

export function startGraph() {
  const area = document.querySelector<HTMLElement>('.playground')!;
  const graph = area.querySelector<HTMLElement>('.graph')!;
  const canvas = graph.querySelector('canvas')!;
  const ctx = graph.querySelector<HTMLCanvasElement>('.lines')!.getContext('2d')!;
  const reduced = matchMedia('(prefers-reduced-motion: reduce)');
  const gl = canvas.getContext('webgl2', { alpha: true });
  const field = gl && particleField(canvas, gl);
  const labels: HTMLButtonElement[] = [];
  const tabs = area.querySelectorAll<HTMLButtonElement>('[data-board]');
  const add = area.querySelector<HTMLButtonElement>('[data-add]')!;
  const connect = area.querySelector<HTMLButtonElement>('[data-connect]')!;
  const undo = area.querySelector<HTMLButtonElement>('[data-undo]')!;
  const empty = area.querySelector<HTMLElement>('.empty')!;
  const form = area.querySelector('form')!;
  const input = form.querySelector('input')!;
  const hint = area.querySelector<HTMLElement>('#move-hint')!;
  const sessions = boards.map(board => ({ board, view: { x: 0, y: 0, zoom: 1 }, undoStack: [] as (() => void)[] }));
  let { board, view, undoStack } = sessions[0];
  let mode: 'add' | 'connect' | 'move' = 'move';
  let source = -1;
  let moved = false;
  let placement = { x: 0, y: 0 };
  const zoomLabel = document.querySelector<HTMLElement>('[data-zoom]')!;
  const status = area.querySelector<HTMLElement>('[data-status]')!;
  let scaleX = 1;
  let scaleY = 1;
  let width = 0;
  let height = 0;
  let elapsed = 0;
  let frame = 0;
  let visible = false;
  let transition: ReturnType<typeof animate> | undefined;
  const pause = document.querySelector<HTMLButtonElement>('[data-pause]')!;
  let paused = reduced.matches;

  // Give the examples more vertical space in narrow viewports.
  function baseScale() {
    return { x: (width - Math.max(78, width * .16)) / 1844, y: (height - 82) / 1030 };
  }

  function draw() {
    if (!width || !height) return;
    const base = baseScale();
    scaleX = base.x * view.zoom;
    scaleY = base.y * view.zoom;
    const factor = Math.min(1.16, Math.max(.75, width / 750 * Math.sqrt(view.zoom)));
    graph.style.setProperty('--scale', String(factor));
    const dimensions = labels.map(label => ({ w: label.offsetWidth * factor / 2, h: label.offsetHeight * factor / 2 }));
    const boxes = labels.map((label, index) => {
      const node = board.nodes[index];
      const x = (node.x - view.x) * scaleX + width / 2;
      const y = (node.y - view.y) * scaleY + height / 2;
      label.style.left = x + 'px';
      label.style.top = y + 'px';
      label.inert = label !== document.activeElement && (x < 0 || x > width || y < 0 || y > height);
      return { x, y, ...dimensions[index] };
    });
    ctx.clearRect(0, 0, width, height);
    const curves = drawLinks(ctx, boxes, board, 11 * factor);
    field?.setCurves(curves);
    field?.render(elapsed);
    const grid = 24 * view.zoom;
    graph.style.backgroundSize = grid + 'px ' + grid + 'px';
    graph.style.backgroundPosition = (width / 2 - view.x * scaleX) + 'px ' + (height / 2 - view.y * scaleY) + 'px';
    zoomLabel.textContent = Math.round(view.zoom * 100) + '%';
    undo.disabled = !undoStack.length;
    connect.disabled = labels.length < 2;
    empty.hidden = labels.length !== 0 || !form.hidden;
  }

  function updatePlayback() {
    cancelAnimationFrame(frame);
    pause.textContent = paused ? '播放粒子' : '暂停粒子';
    if (paused || !visible || document.hidden || !field || !board.edges.length) return;
    let last = performance.now();
    function tick(now: number) {
      if (now - last >= 1000 / 40) {
        elapsed += Math.min(now - last, 100) / 1000;
        last = now;
        field?.render(elapsed);
      }
      frame = requestAnimationFrame(tick);
    }
    frame = requestAnimationFrame(tick);
  }

  pause.hidden = !gl;
  pause.addEventListener('click', () => {
    paused = !paused;
    updatePlayback();
  });
  reduced.addEventListener('change', () => {
    paused = reduced.matches;
    updatePlayback();
  });
  document.addEventListener('visibilitychange', updatePlayback);
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    updatePlayback();
  }).observe(graph);

  new ResizeObserver(([entry]) => {
    ({ width, height } = entry.contentRect);
    if (!width || !height) return;
    const ratio = Math.min(devicePixelRatio, 2);
    ctx.canvas.width = width * ratio;
    ctx.canvas.height = height * ratio;
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    field?.resize(width, height);
    draw();
  }).observe(graph);

  function flyTo(x: number, y: number, zoom: number) {
    transition?.stop();
    const start = { ...view };
    transition = animate(0, 1, {
      duration: reduced.matches ? 0 : .5,
      ease: [.22, 1, .36, 1],
      onUpdate(progress) {
        view.x = start.x + (x - start.x) * progress;
        view.y = start.y + (y - start.y) * progress;
        view.zoom = start.zoom + (zoom - start.zoom) * progress;
        draw();
      },
    });
  }

  const limit = (zoom: number) => Math.min(4, Math.max(Math.min(.35, view.zoom), zoom));
  function fit() {
    if (!labels.length) return flyTo(0, 0, 1);
    const xs = board.nodes.map(node => node.x);
    const ys = board.nodes.map(node => node.y);
    const left = Math.min(...xs), right = Math.max(...xs);
    const top = Math.min(...ys), bottom = Math.max(...ys);
    const padding = Math.max(...labels.map(label => label.offsetWidth)) + 28;
    const base = baseScale();
    const zoomX = (width - padding) / Math.max(1, right - left) / base.x;
    const zoomY = (height - 85) / Math.max(1, bottom - top) / base.y;
    flyTo((left + right) / 2, (top + bottom) / 2, Math.min(1, zoomX, zoomY));
  }
  area.querySelector('[data-fit]')!.addEventListener('click', fit);
  document.querySelector('[data-in]')!.addEventListener('click', () => flyTo(view.x, view.y, limit(view.zoom * 1.3)));
  document.querySelector('[data-out]')!.addEventListener('click', () => flyTo(view.x, view.y, limit(view.zoom / 1.3)));
  // Let a normal page scroll pass over the canvas until the user activates it.
  graph.addEventListener('wheel', event => {
    if (!graph.matches(':focus-within') || event.ctrlKey) return;
    event.preventDefault();
    transition?.stop();
    const rect = graph.getBoundingClientRect();
    const zoom = limit(view.zoom * Math.exp(-event.deltaY * (event.deltaMode ? .035 : .0016)));
    const shift = 1 - view.zoom / zoom;
    view.x += (event.clientX - rect.left - width / 2) * shift / scaleX;
    view.y += (event.clientY - rect.top - height / 2) * shift / scaleY;
    view.zoom = zoom;
    draw();
  }, { passive: false });

  function setMode(next: typeof mode) {
    mode = next;
    source = -1;
    form.hidden = true;
    graph.dataset.mode = mode;
    labels.forEach(label => label.classList.remove('source'));
    add.setAttribute('aria-pressed', String(mode === 'add'));
    connect.setAttribute('aria-pressed', String(mode === 'connect'));
    const tips = {
      add: '点击空白处放置节点，或按 Insert 放在视图中心',
      connect: '依次点击两个节点，箭头指向第二个节点',
      move: '双击空白处新建 · 拖动节点或画布 · 刷新后复原',
    };
    hint.textContent = tips[next];
    empty.hidden = labels.length > 0;
  }

  function choose(index: number) {
    if (mode !== 'connect') {
      const { x, y } = board.nodes[index];
      return flyTo(x, y, Math.max(view.zoom, 1.25));
    }
    if (source === -1) {
      source = index;
      labels[index].classList.add('source');
      hint.textContent = '从「' + board.nodes[index].name + '」出发，点击另一个节点';
      return;
    }
    if (source === index || board.edges.some(edge => edge.from === source && edge.to === index)) {
      hint.textContent = source === index ? '请选择另一个节点' : '已有这条连线，请选择其他终点';
      return;
    }
    board.edges.push({ from: source, to: index });
    undoStack.push(() => board.edges.pop());
    setMode('move');
    draw();
    updatePlayback();
  }

  function placeLabel(node: Idea, index: number) {
    const label = document.createElement('button');
    label.className = 'node';
    label.classList.toggle('note', !!node.note);
    label.classList.toggle('highlight', node.color === '#d0fc66');
    label.style.setProperty('--color', node.color);
    label.textContent = node.name;
    label.title = node.name;
    label.setAttribute('aria-description', '点击定位，方向键移动');
    label.addEventListener('click', event => {
      if (!event.detail || !moved) choose(index);
    });
    labels.push(label);
    graph.append(label);
  }

  function switchBoard(index: number) {
    transition?.stop();
    ({ board, view, undoStack } = sessions[index]);
    tabs.forEach((tab, i) => tab.setAttribute('aria-pressed', String(i === index)));
    labels.splice(0).forEach(label => label.remove());
    board.nodes.forEach(placeLabel);
    setMode(board.nodes.length ? 'move' : 'add');
    draw();
    updatePlayback();
  }
  tabs.forEach((tab, i) => tab.addEventListener('click', () => switchBoard(i)));
  switchBoard(0);
  document.querySelector('[data-create]')!.addEventListener('click', () => {
    switchBoard(sessions.length - 1);
    setMode('add');
    graph.focus({ preventScroll: true });
    area.scrollIntoView({ block: 'nearest', behavior: reduced.matches ? 'instant' : 'smooth' });
  });
  add.onclick = () => setMode(mode === 'add' ? 'move' : 'add');
  connect.onclick = () => setMode(mode === 'connect' ? 'move' : 'connect');
  undo.onclick = () => {
    undoStack.pop()?.();
    setMode('move');
    draw();
    updatePlayback();
  };

  function editAt(x: number, y: number) {
    transition?.stop();
    placement = { x: view.x + (x - width / 2) / scaleX, y: view.y + (y - height / 2) / scaleY };
    empty.hidden = true;
    form.hidden = false;
    const half = form.offsetWidth / 2;
    form.style.left = Math.max(half, Math.min(width - half, x)) + 'px';
    form.style.top = graph.offsetTop + Math.max(30, Math.min(height - 30, y)) + 'px';
    input.value = '';
    input.focus({ preventScroll: true });
  }
  form.onsubmit = event => {
    event.preventDefault();
    const name = input.value.trim();
    if (!name) return;
    const node = { name, ...placement, color: '#86baff' };
    placeLabel(node, board.nodes.length);
    board.nodes.push(node);
    undoStack.push(() => {
      labels.pop()?.remove();
      board.nodes.pop();
    });
    setMode('move');
    draw();
    graph.focus({ preventScroll: true });
  };
  function cancel() {
    setMode('move');
    graph.focus({ preventScroll: true });
  }
  form.querySelector<HTMLButtonElement>('[data-cancel]')!.onclick = cancel;
  area.addEventListener('keydown', event => {
    if (event.isComposing) return;
    if (event.key === 'Escape') cancel();
    if (event.key === 'Insert' && form.hidden) editAt(width / 2, height / 2);
  });
  function newIdea(event: MouseEvent) {
    if (event.target !== graph || moved || !form.hidden) return;
    const rect = graph.getBoundingClientRect();
    editAt(event.clientX - rect.left, event.clientY - rect.top);
  }
  graph.ondblclick = newIdea;
  graph.onclick = event => {
    if (mode === 'add' || !labels.length) newIdea(event);
  };

  function remember(node: Idea) {
    const { x, y } = node;
    undoStack.push(() => Object.assign(node, { x, y }));
  }
  graph.addEventListener('pointerdown', event => {
    if (!event.isPrimary || event.button !== 0) return;
    if (!form.hidden) cancel();
    transition?.stop();
    const index = labels.indexOf(event.target as HTMLButtonElement);
    const handle = labels[index] ?? graph;
    handle.focus({ preventScroll: true });
    handle.setPointerCapture(event.pointerId);
    const target = board.nodes[index] ?? view;
    const { x, y } = target;
    const direction = index < 0 ? -1 : 1;
    moved = false;
    graph.onpointermove = next => {
      if (next.pointerId !== event.pointerId) return;
      const dx = next.clientX - event.clientX;
      const dy = next.clientY - event.clientY;
      if (!moved && Math.hypot(dx, dy) < 4) return;
      if (!moved && index >= 0) remember(board.nodes[index]);
      moved = true;
      target.x = x + dx * direction / scaleX;
      target.y = y + dy * direction / scaleY;
      draw();
    };
    handle.onlostpointercapture = () => {
      if (moved && index >= 0) status.textContent = board.nodes[index].name + '已移动';
      graph.onpointermove = null;
      handle.onlostpointercapture = null;
    };
  });
  graph.addEventListener('keydown', event => {
    const index = labels.indexOf(event.target as HTMLButtonElement);
    const dx = Number(event.key === 'ArrowRight') - Number(event.key === 'ArrowLeft');
    const dy = Number(event.key === 'ArrowDown') - Number(event.key === 'ArrowUp');
    if (!dx && !dy) return;
    event.preventDefault();
    transition?.stop();
    if (index >= 0) remember(board.nodes[index]);
    const target = board.nodes[index] ?? view;
    target.x += dx * 18 / scaleX;
    target.y += dy * 18 / scaleY;
    draw();
    if (index >= 0) {
      status.textContent = board.nodes[index].name + '已移动';
      const rect = labels[index].getBoundingClientRect();
      const bounds = graph.getBoundingClientRect();
      if (rect.left < bounds.left || rect.right > bounds.right || rect.top < bounds.top || rect.bottom > bounds.bottom) {
        flyTo(target.x, target.y, view.zoom);
      }
    }
  });
}
