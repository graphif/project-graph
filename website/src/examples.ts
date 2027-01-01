export type Side = 'left' | 'right' | 'up' | 'down';
export type Idea = { name: string; x: number; y: number; color: string; note?: boolean };
export type Link = { from: number; to: number; source?: Side; target?: Side };
export type Board = { title: string; nodes: Idea[]; edges: Link[] };

// Use the desktop projects’ connections with extra room for labels on narrow screens.
export const boards: Board[] = [
  {
    title: '雾岛手稿',
    nodes: [
      { name: '失踪的船长', x: -815, y: -238, color: '#efac77' },
      { name: '航海日志', x: -500, y: -440, color: '#86baff' },
      { name: '倒流的潮汐', x: 160, y: -395, color: '#65daca' },
      { name: '钟楼', x: 473, y: -110, color: '#c2a1fc' },
      { name: '午夜来信', x: 886, y: -355, color: '#efac77' },
      { name: '灯塔', x: -65, y: -8, color: '#d0fc66' },
      { name: '守塔人', x: -595, y: 154, color: '#efac77' },
      { name: '暗礁', x: 275, y: 380, color: '#65daca' },
      { name: '旧船坞', x: 735, y: 231, color: '#86baff' },
      { name: '搁浅的船', x: -320, y: 495, color: '#86baff' },
      { name: '密钥藏在哪？', x: -888, y: 384, color: '#b5b6bc', note: true },
      { name: '结尾留白', x: 790, y: 508, color: '#b5b6bc', note: true },
    ],
    edges: [
      { from: 0, to: 1, source: 'up', target: 'left' },
      { from: 1, to: 2, source: 'right', target: 'left' },
      { from: 2, to: 3, source: 'right', target: 'up' },
      { from: 3, to: 5, source: 'left', target: 'right' },
      { from: 5, to: 2, source: 'up', target: 'down' },
      { from: 4, to: 3, source: 'down', target: 'right' },
      { from: 6, to: 5, source: 'right', target: 'left' },
      { from: 6, to: 0, source: 'up', target: 'down' },
      { from: 5, to: 7, source: 'down', target: 'up' },
      { from: 7, to: 9, source: 'left', target: 'right' },
      { from: 9, to: 6, source: 'left', target: 'down' },
      { from: 8, to: 7, source: 'left', target: 'right' },
      { from: 3, to: 8, source: 'down', target: 'up' },
    ],
  },
  {
    title: '街区活力',
    nodes: [
      { name: '夜间客流', x: -188, y: -36, color: '#d0fc66' },
      { name: '小店收入', x: -566, y: -390, color: '#efac77' },
      { name: '夜市摊位', x: -922, y: 36, color: '#efac77' },
      { name: '街头演出', x: -640, y: 290, color: '#65daca' },
      { name: '公共空间', x: 0, y: 462, color: '#65daca' },
      { name: '居民投诉', x: 620, y: 76, color: '#c2a1fc' },
      { name: '夜间噪声', x: 255, y: -229, color: '#c2a1fc' },
      { name: '营业时长', x: 710, y: -408, color: '#86baff' },
      { name: '隔音改造', x: -40, y: -513, color: '#86baff' },
      { name: '邻里公约', x: 720, y: 432, color: '#efac77' },
      { name: '周末试行？', x: -907, y: 498, color: '#b5b6bc', note: true },
    ],
    edges: [
      { from: 0, to: 1, source: 'up', target: 'right' },
      { from: 1, to: 2, source: 'left', target: 'up' },
      { from: 2, to: 0, source: 'right', target: 'left' },
      { from: 3, to: 0, source: 'up', target: 'down' },
      { from: 4, to: 3, source: 'left', target: 'right' },
      { from: 0, to: 6, source: 'right', target: 'down' },
      { from: 6, to: 5, source: 'right', target: 'up' },
      { from: 5, to: 7, source: 'right', target: 'down' },
      { from: 7, to: 6, source: 'left', target: 'up' },
      { from: 1, to: 8, source: 'up', target: 'left' },
      { from: 8, to: 6, source: 'right', target: 'left' },
      { from: 5, to: 9, source: 'down', target: 'right' },
      { from: 9, to: 4, source: 'left', target: 'right' },
      { from: 2, to: 3, source: 'down', target: 'left' },
    ],
  },
  { title: '我的画布', nodes: [], edges: [] },
];
