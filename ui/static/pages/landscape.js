// Paints a landscape with sun, moon, clouds and weather on a canvas. It knows nothing about the game:
// everything comes in as { hour, rain, snow, fog, cloud, wind }.

const WHITE = [255, 255, 255];

// The sky by height of the sun, from -1 (midnight) over 0 (horizon) to 1 (noon): top, middle, horizon
const SKY = [
  {
    height: -1,
    colours: [
      [3, 5, 14],
      [7, 11, 28],
      [14, 21, 44],
    ],
  },
  {
    height: -0.4,
    colours: [
      [5, 8, 24],
      [13, 20, 50],
      [28, 37, 74],
    ],
  },
  {
    height: -0.17,
    colours: [
      [17, 22, 60],
      [58, 48, 104],
      [146, 82, 110],
    ],
  },
  {
    height: -0.02,
    colours: [
      [42, 58, 116],
      [156, 96, 124],
      [255, 132, 86],
    ],
  },
  {
    height: 0.12,
    colours: [
      [72, 112, 176],
      [176, 160, 178],
      [255, 190, 128],
    ],
  },
  {
    height: 0.36,
    colours: [
      [56, 122, 204],
      [118, 174, 228],
      [202, 222, 234],
    ],
  },
  {
    height: 1,
    colours: [
      [32, 100, 196],
      [84, 156, 230],
      [174, 212, 240],
    ],
  },
];

const CLOUD = { width: 320, height: 130 };

const clamp = x => Math.max(0, Math.min(1, x));
const mix = (a, b, part) => a.map((x, i) => Math.round(x + (b[i] - x) * part));
export const rgba = ([r, g, b], alpha = 1) => `rgba(${r},${g},${b},${alpha})`;
const random = (length, make) => Array.from({ length }, make);

function skyColours(height) {
  const upper = Math.max(
    1,
    SKY.findIndex(stage => stage.height >= height),
  );
  const [from, to] = [SKY[upper - 1], SKY[upper]];
  const part = clamp((height - from.height) / (to.height - from.height));
  return from.colours.map((colour, i) => mix(colour, to.colours[i], part));
}

// The outline of hills: a sum of waves that always looks the same for a seed
function hillShape(seed, roughness) {
  const waves = [1, 2.3, 4.7, 9.1].map((frequency, i) => ({
    frequency,
    phase: Math.sin(seed * (i + 3) * 12.9) * 6.28,
    height: roughness / (i + 1.4),
  }));
  return x => waves.reduce((sum, w) => sum + Math.sin(x * w.frequency * 6.28 + w.phase) * w.height, 0);
}

// A cloud in white. It gets its colour in every frame, on a second canvas.
function cloudShape(seed) {
  const shape = Object.assign(document.createElement('canvas'), CLOUD);
  const g = shape.getContext('2d');
  for (let i = 0; i < 9; i++) {
    const bulge = Math.abs(Math.sin(seed * (i + 1) * 7.3));
    const radius = 26 + bulge * 30 * Math.sin(((i + 0.6) / 9.2) * Math.PI);
    const x = 60 + (i / 8) * 200;
    const y = 88 - radius * 0.6;
    const soft = g.createRadialGradient(x, y, 0, x, y, radius * 1.25);
    soft.addColorStop(0, '#ffff');
    soft.addColorStop(0.45, '#fffc');
    soft.addColorStop(1, '#fff0');
    g.fillStyle = soft;
    g.fillRect(0, 0, CLOUD.width, CLOUD.height);
  }
  const tinted = Object.assign(document.createElement('canvas'), CLOUD);
  return { shape, tinted, g: tinted.getContext('2d') };
}

export class Landscape {
  constructor(context) {
    this.g = context;
    this.width = 0;
    this.height = 0;
    this.lightning = 0;
    this.stars = random(150, () => ({ x: Math.random(), y: Math.random() * 0.72, size: Math.random() }));
    this.drops = random(420, () => ({
      x: Math.random(),
      y: Math.random(),
      speed: 0.5 + Math.random() * 0.5,
    }));
    this.clouds = random(13, (_, i) => ({
      x: ((i * 0.618) % 1) * 1.5 - 0.25,
      y: 0.06 + ((i * 0.37) % 1) * 0.34,
      size: 0.16 + ((i * 0.53) % 1) * 0.16,
    }));
    this.cloudShapes = [3, 8, 14].map(cloudShape);
    this.hills = [hillShape(1.7, 0.045), hillShape(2.9, 0.05), hillShape(4.2, 0.035)];
  }

  // moving is false if things should stand still. pointer is the mouse from -0.5 to 0.5, grabbed is 1
  // while the sun gets dragged. Returns the colour of the light that falls on the surroundings.
  paint(weather, { time, seconds, moving, pointer, grabbed }) {
    Object.assign(this, { weather, time, seconds, moving, pointer, grabbed });
    this.horizon = this.height * 0.74;
    this.mixColours();
    this.paintSky();
    this.paintStars();
    this.paintSun();
    this.paintMoon();
    this.paintClouds();
    this.paintLightning();
    this.paintHills();
    this.paintFog();
    if (weather.rain > 0.005) this.paintRain();
    if (weather.snow > 0.005) this.paintSnow();
    return mix(this.middle, this.low, 0.5);
  }

  mixColours() {
    const { hour, rain, snow, cloud } = this.weather;
    this.sunHeight = -Math.cos((hour / 24) * 2 * Math.PI);
    this.light = clamp(this.sunHeight * 1.9 + 0.42);
    this.twilight = clamp(1 - Math.abs(this.sunHeight - 0.02) * 4.2);
    this.isMorning = hour < 12;
    this.wetness = Math.max(rain, snow * 0.8);
    this.grey = clamp(Math.max(this.wetness * 1.25, (cloud - 0.9) * 0.34)) * 0.9;

    let [top, middle, low] = skyColours(this.sunHeight);
    if (this.twilight) {
      // rosy in the morning, red in the evening
      low = mix(low, this.isMorning ? [255, 168, 150] : [255, 96, 54], this.twilight * 0.38);
      middle = mix(middle, this.isMorning ? [206, 138, 168] : [196, 84, 96], this.twilight * 0.3);
    }
    const daylight = this.light * (1 - rain * 0.34);
    this.top = mix(top, mix([9, 11, 17], [98, 108, 122], daylight), this.grey);
    this.middle = mix(middle, mix([14, 17, 25], [134, 144, 156], daylight), this.grey);
    this.low = mix(low, mix([20, 24, 33], [170, 178, 186], daylight), this.grey);
    this.mist = mix(this.low, mix([26, 30, 40], [206, 212, 218], this.light), 0.55);
  }

  paintSky() {
    const { g, width, height, horizon } = this;
    const gradient = g.createLinearGradient(0, 0, 0, horizon);
    gradient.addColorStop(0, rgba(this.top));
    gradient.addColorStop(0.58, rgba(this.middle));
    gradient.addColorStop(1, rgba(this.low));
    g.fillStyle = gradient;
    g.fillRect(0, 0, width, height);
  }

  paintStars() {
    const { g, width, height, time } = this;
    const visible = clamp(-this.sunHeight * 2.6 + 0.05) * (1 - this.grey) * (1 - this.weather.fog * 0.8);
    if (visible < 0.02) return;
    g.fillStyle = '#e9eeff';
    for (const { x, y, size } of this.stars) {
      const twinkle = this.moving ? 0.72 + 0.28 * Math.sin(time / 1400 + size * 40) : 1;
      g.globalAlpha = visible * (0.3 + 0.7 * size) * twinkle;
      g.fillRect(x * width, y * height, 0.8 + size * 1.1, 0.8 + size * 1.1);
    }
    g.globalAlpha = 1;
  }

  // From left to right the day goes from 0 to 24 o'clock.
  placeAt(hour) {
    const y = this.horizon + Math.cos((hour / 24) * 2 * Math.PI) * this.height * 0.54;
    return [(hour / 24) * this.width, y];
  }

  get discRadius() {
    return Math.max(14, Math.min(26, this.width * 0.026)) * (1 + this.grabbed * 0.14);
  }

  halo(x, y, radius, colour, alpha) {
    const { g } = this;
    const glow = g.createRadialGradient(x, y, 0, x, y, radius);
    glow.addColorStop(0, rgba(colour, alpha));
    glow.addColorStop(0.25, rgba(colour, alpha * 0.42));
    glow.addColorStop(0.6, rgba(colour, alpha * 0.1));
    glow.addColorStop(1, rgba(colour, 0));
    g.fillStyle = glow;
    g.fillRect(x - radius, y - radius, radius * 2, radius * 2);
  }

  paintSun() {
    const { g, sunHeight, twilight, grey } = this;
    const [x, y] = this.placeAt(this.weather.hour);
    const radius = this.discRadius;
    const clear = 1 - grey * 0.92;
    const colour =
      sunHeight > 0.3
        ? mix([255, 226, 160], [255, 250, 232], clamp((sunHeight - 0.3) / 0.5))
        : mix([255, 104, 58], [255, 226, 160], clamp((sunHeight + 0.05) / 0.35));
    g.globalCompositeOperation = 'screen';
    this.halo(x, y, radius * 9, colour, 0.62 * clear);
    this.halo(x, y, radius * 3, colour, 0.6 * clear);
    if (twilight > 0.02) {
      // glow along the horizon
      g.save();
      g.translate(x, this.horizon);
      g.scale(1, 0.2);
      this.halo(0, 0, this.width * 0.5, colour, 0.5 * twilight * clear);
      g.restore();
    }
    g.globalCompositeOperation = 'source-over';
    g.fillStyle = rgba(mix(colour, WHITE, 0.35), 1 - grey * 0.9);
    g.beginPath();
    g.arc(x, y, radius, 0, 7);
    g.fill();
  }

  paintMoon() {
    const { g } = this;
    const visible = clamp(-this.sunHeight * 3 + 0.3) * (1 - this.grey * 0.9);
    if (visible < 0.01) return;
    const [x, y] = this.placeAt((this.weather.hour + 12) % 24);
    g.globalCompositeOperation = 'screen';
    this.halo(x, y, this.discRadius * 5, [170, 190, 235], 0.26 * visible);
    g.globalCompositeOperation = 'source-over';

    // A crescent in one shape: the edge of the moon outside, that of its shadow inside
    const outer = this.discRadius * 0.78;
    const inner = outer * 0.86;
    const offset = outer * 0.5;
    const tilt = -0.5;
    const outerAngle = Math.acos((offset ** 2 + outer ** 2 - inner ** 2) / (2 * offset * outer));
    const innerAngle = Math.acos((offset ** 2 + inner ** 2 - outer ** 2) / (2 * offset * inner));
    const shadowX = x + Math.cos(tilt) * offset;
    const shadowY = y + Math.sin(tilt) * offset;
    g.beginPath();
    g.arc(x, y, outer, tilt + outerAngle, tilt - outerAngle + Math.PI * 2);
    g.arc(shadowX, shadowY, inner, tilt + Math.PI + innerAngle, tilt + Math.PI - innerAngle, true);
    g.closePath();
    g.fillStyle = rgba([240, 243, 252], visible);
    g.fill();
  }

  tintClouds() {
    const { light, twilight, grey } = this;
    const byDay = mix([52, 60, 88], WHITE, light);
    const bySun = mix(byDay, this.isMorning ? [255, 196, 184] : [255, 158, 116], twilight * 0.75);
    const bright = mix(bySun, mix([40, 46, 58], [176, 184, 194], light), grey);
    const dark = mix(mix(bright, this.middle, 0.55), mix([20, 23, 31], [104, 112, 124], light), grey * 0.7);
    for (const { shape, g } of this.cloudShapes) {
      g.globalCompositeOperation = 'copy';
      g.drawImage(shape, 0, 0);
      g.globalCompositeOperation = 'source-in';
      const gradient = g.createLinearGradient(0, 18, 0, 108);
      gradient.addColorStop(0, rgba(bright));
      gradient.addColorStop(1, rgba(dark));
      g.fillStyle = gradient;
      g.fillRect(0, 0, CLOUD.width, CLOUD.height);
    }
  }

  paintClouds() {
    const { g, width, height, weather, grey, light } = this;
    const amount = clamp(weather.cloud * 0.34 + this.wetness * 0.8);
    if (amount < 0.02) return;
    this.tintClouds();
    const shown = this.clouds.length * Math.min(1, 0.12 + amount);
    this.clouds.forEach((cloud, i) => {
      if (this.moving) {
        cloud.x += this.seconds * (0.003 + weather.wind * 0.0012) * (0.5 + cloud.size * 2);
        if (cloud.x > 1.25) cloud.x -= 1.5;
      }
      const alpha = clamp(shown - i) * (0.55 + grey * 0.35) * (0.35 + light * 0.65 + grey * 0.2);
      if (alpha < 0.01) return;
      const w = cloud.size * Math.max(width, 620) * (1 + grey * 0.7);
      const h = w * (CLOUD.height / CLOUD.width);
      const x = cloud.x * width - w / 2 + this.pointer * 14 * (1 + cloud.size);
      g.globalAlpha = Math.min(0.95, alpha);
      g.drawImage(this.cloudShapes[i % this.cloudShapes.length].tinted, x, cloud.y * height - h / 2, w, h);
    });
    g.globalAlpha = 1;
  }

  paintLightning() {
    const isStorm = this.weather.rain > 0.6 && this.moving;
    if (isStorm && Math.random() < this.seconds * 0.1) this.lightning = 1;
    if (this.lightning < 0.02) return;
    this.g.fillStyle = rgba([226, 234, 255], this.lightning * 0.32);
    this.g.fillRect(0, 0, this.width, this.height);
    this.lightning *= 0.0008 ** this.seconds;
  }

  // Hazy at the back, strong in front, white with snow
  paintHills() {
    const { g, width, height, light, grey, twilight, weather } = this;
    const byDay = [
      [126, 158, 174],
      [84, 122, 100],
      [44, 76, 54],
    ];
    const byNight = [
      [16, 21, 42],
      [10, 14, 28],
      [6, 8, 16],
    ];
    const snow = mix([48, 56, 78], [232, 239, 247], light);
    const covered = clamp(weather.snow * 1.5);
    this.hills.forEach((shape, i) => {
      let colour = mix(byNight[i], byDay[i], light * (1 - grey * 0.35));
      colour = mix(colour, this.low, twilight * (0.34 - i * 0.1) * (1 - grey));
      colour = mix(colour, snow, covered * (0.82 - i * 0.12));
      colour = mix(colour, this.mist, clamp(0.1 - i * 0.05 + weather.fog * (1.05 - i * 0.28)));
      const ground = this.horizon - height * 0.05 + i * height * 0.085;
      const shift = this.pointer * 0.008 * (i + 1);
      g.fillStyle = rgba(colour);
      g.beginPath();
      g.moveTo(0, height);
      for (let x = 0; x <= width + 3; x += 3) {
        g.lineTo(x, ground - shape((x / width) * (1 - i * 0.15) + shift) * height * 1.15);
      }
      g.lineTo(width, height);
      g.fill();
    });
  }

  paintFog() {
    const { g, width, height, mist } = this;
    const { fog } = this.weather;
    if (fog < 0.01) return;
    const gradient = g.createLinearGradient(0, height * 0.2, 0, height);
    gradient.addColorStop(0, rgba(mist, fog * 0.25));
    gradient.addColorStop(0.6, rgba(mist, Math.min(0.8, fog * 0.9)));
    gradient.addColorStop(1, rgba(mist, Math.min(0.62, fog * 0.7)));
    g.fillStyle = gradient;
    g.fillRect(0, 0, width, height);
  }

  get lean() {
    return Math.min(1.2, this.weather.wind * 0.06);
  }

  // Moves as many drops as there should be and returns where they are.
  fall(amount, speed, drift = () => 0) {
    const falling = this.drops.slice(0, Math.min(this.drops.length, amount * this.drops.length));
    return falling.map((drop, i) => {
      if (this.moving) {
        const way = this.seconds * speed * drop.speed;
        drop.y += way;
        drop.x += way * this.lean + drift(i);
        if (drop.y > 1) {
          drop.y -= 1.05;
          drop.x = Math.random();
        }
        if (drop.x > 1) drop.x -= 1;
      }
      return { x: drop.x * this.width, y: drop.y * this.height, size: drop.speed };
    });
  }

  paintRain() {
    const { g } = this;
    g.strokeStyle = rgba(mix([120, 138, 170], [222, 232, 244], this.light), 0.45);
    g.lineWidth = 1;
    g.beginPath();
    for (const { x, y, size } of this.fall(this.weather.rain, 1.15)) {
      g.moveTo(x, y);
      g.lineTo(x - this.lean * 15 * size, y - 15 * size);
    }
    g.stroke();
  }

  paintSnow() {
    const { g } = this;
    const drift = i => Math.sin(this.time / 1100 + i) * this.seconds * 0.016;
    g.fillStyle = rgba(mix([168, 178, 204], WHITE, this.light), 0.9);
    g.beginPath();
    for (const { x, y, size } of this.fall(this.weather.snow, 0.1, drift)) {
      g.moveTo(x + 1.5 * size, y);
      g.arc(x, y, 1.5 * size, 0, 7);
    }
    g.fill();
  }
}
