import {
  AdditiveBlending, Float32BufferAttribute, InstancedBufferAttribute, InstancedBufferGeometry,
  OrthographicCamera, Points, Scene, ShaderMaterial, WebGLRenderer,
} from 'three';

// Each connection is an instance of the same particle cloud. Only the Bézier
// controls change during a drag. Animation needs just the time uniform.
export function particleField(canvas: HTMLCanvasElement, context: WebGL2RenderingContext) {
  const renderer = new WebGLRenderer({ canvas, context, alpha: true });
  const scene = new Scene();
  const camera = new OrthographicCamera(0, 1, 0, 1, 1, 500);
  camera.position.z = 200;
  const samples = new Float32BufferAttribute(Float32Array.from({ length: 1350 * 3 }, () => Math.random()), 3);
  const uniforms = { time: { value: 0 }, density: { value: 1 } };
  const material = new ShaderMaterial({
    uniforms,
    transparent: true,
    depthWrite: false,
    blending: AdditiveBlending,
    vertexShader: `
      attribute vec4 startCurve, endCurve;
      attribute vec3 tint;
      uniform float time, density;
      varying vec4 light;
      float hash(float n) { return fract(sin(n) * 43758.5453); }
      void main() {
        float seed = position.x * 2. - 1.;
        float t = fract(position.z + time * (0.08 + position.y * 0.12));
        vec2 a = mix(startCurve.xy, startCurve.zw, t);
        vec2 b = mix(startCurve.zw, endCurve.xy, t);
        vec2 c = mix(endCurve.xy, endCurve.zw, t);
        vec2 left = mix(a, b, t);
        vec2 right = mix(b, c, t);
        vec2 spine = mix(left, right, t);
        vec2 delta = right - left;
        vec2 normal = vec2(-delta.y, delta.x) / max(length(delta), 0.001);
        float phase = floor(seed * 13.) * 2.4 + t * 6. + time * .55;
        float radius = sin(t * 3.14159) * (1. + 8. * seed * seed);
        float dust = pow(hash(seed * 14.3), 8.);
        float jitter = (hash(seed * 103.) - .5) * (1. + dust * 38.);
        float depth = radius * cos(phase) + jitter;
        vec2 center = spine + normal * (sin(phase) * radius + jitter);
        gl_Position = projectionMatrix * modelViewMatrix * vec4(center, depth, 1.);
        float lum = hash(seed * 7.2);
        gl_PointSize = density * (1. + 1.35 * lum + 1.1 * dust + depth * .018);
        float pulse = pow(max(0., cos(t * 6.283 - time * 1.45)), 9.);
        light = vec4(mix(tint, vec3(1.), lum * lum * .3), (.12 + lum * .3 + pulse * .32) * (1. - .54 * dust) * smoothstep(.0, .12, t) * smoothstep(.04, .25, 1. - t));
      }
    `,
    fragmentShader: `
      varying vec4 light;
      void main() {
        float brightness = 1. - smoothstep(.08, .5, distance(gl_PointCoord, vec2(.5)));
        gl_FragColor = vec4(light.rgb, light.a * brightness);
      }
    `,
  });
  const particles = new Points(new InstancedBufferGeometry(), material);
  particles.frustumCulled = false;
  scene.add(particles);
  return {
    resize(width: number, height: number) {
      const ratio = Math.min(devicePixelRatio, 2);
      renderer.setPixelRatio(ratio);
      renderer.setSize(width, height, false);
      camera.right = width;
      camera.bottom = height;
      camera.updateProjectionMatrix();
      uniforms.density.value = ratio * Math.min(1.2, Math.max(.75, width / 680));
    },
    setCurves(curves: { points: number[]; color: string }[]) {
      let geometry = particles.geometry;
      if (geometry.instanceCount !== curves.length) {
        geometry.dispose();
        geometry = particles.geometry = new InstancedBufferGeometry();
        geometry.instanceCount = curves.length;
        geometry.setAttribute('position', samples);
        for (const name of ['startCurve', 'endCurve', 'tint']) {
          const size = name === 'tint' ? 3 : 4;
          geometry.setAttribute(name, new InstancedBufferAttribute(new Float32Array(curves.length * size), size));
        }
      }
      const { startCurve, endCurve, tint } = geometry.attributes;
      curves.forEach(({points, color}, index) => {
        const rgb = Number.parseInt(color.slice(1), 16);
        tint.setXYZ(index, (rgb >> 16) / 255, ((rgb >> 8) & 255) / 255, (rgb & 255) / 255);
        startCurve.setXYZW(index, points[0], points[1], points[2], points[3]);
        endCurve.setXYZW(index, points[4], points[5], points[6], points[7]);
      });
      startCurve.needsUpdate = endCurve.needsUpdate = tint.needsUpdate = true;
      particles.visible = curves.length > 0;
    },
    render(time: number) {
      uniforms.time.value = time;
      renderer.render(scene, camera);
    },
  };
}
