import { command, newestOnly } from '../lib/api.js';
import { hold, iconButton } from '../lib/buttons.js';
import { h, text } from '../lib/dom.js';
import { decimal, t } from '../lib/i18n.js';
import { slider, toggle } from '../lib/inputs.js';
import { setIcon, turnDuring } from '../lib/motion.js';
import { can, live } from '../lib/state.js';
import { segment, tabs } from '../lib/tabs.js';
import { skyScene } from './scene.js';

// 0.50 → 0.5 and 2.00 → 2
const number =
  (digits = 2, unit = '') =>
  value =>
    decimal(
      digits
        ? Number(value)
            .toFixed(digits)
            .replace(/\.?0+$/, '')
        : Number(value).toFixed(0),
    ) + unit;
const degrees = number(0, '°');
const metres = number(0, ' ' + t('m'));

// Values of CEI with their name, symbol and range. Those of one tab stand together.
const SLIDERS = {
  time: {
    dayLength: [
      t('Day length'),
      'timer',
      { min: 60, max: 14400, step: 60, curve: 2, format: v => `${Math.round(v / 60)} ${t('min')}` },
    ],
    dayScale: [
      t('Speed by day'),
      'sun',
      { min: 0.01, max: 100, step: 0.01, curve: 4, format: number(2, '×') },
    ],
    nightScale: [
      t('Speed at night'),
      'moon',
      { min: 0.01, max: 100, step: 0.01, curve: 4, format: number(2, '×') },
    ],
    sunSize: [
      t('Size of the sun'),
      'circle-dot',
      { min: 0, max: 100, step: 0.1, curve: 3, format: number(1) },
    ],
    sunAzimuthOverride: [
      t('Direction of the sun'),
      'compass',
      { min: 0, max: 6.25, step: 0.01, format: v => degrees((v / 6.2832) * 360) },
    ],
    moonScale: [
      t('Size of the moon'),
      'moon',
      { min: 0.005, max: 1, step: 0.005, curve: 2, format: number(3) },
    ],
    moonElevation: [t('Height of the moon'), 'moon', { min: 0, max: 360, format: degrees }],
    moonAzimuth: [t('Direction of the moon'), 'compass', { min: 0, max: 360, format: degrees }],
  },
  weather: {
    rainDrops: [t('Rain and snow'), 'cloud-rain', { min: 0, max: 20000, step: 50, curve: 2 }],
    windMag: [
      t('Wind'),
      'wind',
      { min: 0, max: 100, step: 0.5, curve: 2, format: number(1, ' ' + t('m/s')) },
    ],
    windDir: [t('Wind direction'), 'compass', { min: 0, max: 360, format: degrees }],
    fogDensity: [
      t('Fog'),
      'cloud-fog',
      { min: 0, max: 0.2, step: 0.0001, curve: 3, format: v => number(1, ' %')(v * 500) },
    ],
    fogDensityOffset: [
      t('Fog begins after'),
      'arrow-down-to-line',
      { min: 0, max: 100, step: 0.5, format: number(1, ' ' + t('m')) },
    ],
    fogAtmosphereHeight: [
      t('Height of the fog'),
      'waves',
      { min: 0, max: 10000, step: 10, curve: 2, format: metres },
    ],
    dropSize: [t('Size of the drops'), 'droplet', { min: 0, max: 2, step: 0.01, format: number() }],
    dropMinSpeed: [t('Slowest drops'), 'turtle', { min: 0, max: 2, step: 0.01, format: number() }],
    dropMaxSpeed: [t('Fastest drops'), 'rabbit', { min: 0, max: 2, step: 0.01, format: number() }],
  },
  clouds: {
    cloudCover: [t('Clouds'), 'cloud', { min: 0, max: 5, step: 0.05, format: number() }],
    cloudSpeed: [t('Speed'), 'move', { min: 0, max: 10, step: 0.05, curve: 2, format: number() }],
    cloudHeight: [t('Height'), 'mountain', { min: 0, max: 20, step: 0.1, format: number(1) }],
    cloudExposure: [t('Brightness'), 'aperture', { min: 0, max: 10, step: 0.05, format: number() }],
    cloudCoverOne: [t('Upper clouds'), 'cloudy', { min: 0, max: 5, step: 0.05, format: number() }],
    cloudSpeedOne: [t('Upper speed'), 'move', { min: 0, max: 10, step: 0.05, curve: 2, format: number() }],
    cloudHeightOne: [t('Upper height'), 'mountain', { min: 0, max: 20, step: 0.1, format: number(1) }],
    cloudExposureOne: [t('Upper brightness'), 'aperture', { min: 0, max: 10, step: 0.05, format: number() }],
  },
  light: {
    sunLightBrightness: [t('Sunlight'), 'sun', { min: 0, max: 10, step: 0.05, format: number() }],
    skyBrightness: [t('Brightness of the sky'), 'contrast', { min: 0, max: 200, format: number(0) }],
    rayleighScattering: [
      t('Colour of the sky'),
      'blend',
      { min: 0.0001, max: 0.15, step: 0.0001, curve: 2, format: number(4) },
    ],
    exposure: [t('Exposure'), 'aperture', { min: 0, max: 3, step: 0.01, format: number() }],
    flareScale: [t('Lens flares'), 'sparkles', { min: 0, max: 25, step: 0.1, format: number(1) }],
    occlusionScale: [
      t('Lens flares fade behind things'),
      'eye-off',
      { min: 0, max: 1, step: 0.005, format: number(3) },
    ],
    visibleDistance: [
      t('View distance'),
      'eye',
      { min: 1000, max: 32000, step: 100, format: v => number(1, ' ' + t('km'))(v / 1000) },
    ],
    shadowDistance: [
      t('Shadow distance'),
      'expand',
      { min: 0, max: 12800, step: 50, curve: 2, format: metres },
    ],
    shadowSoftness: [t('Shadow softness'), 'blend', { min: -10, max: 10, step: 0.05, format: number() }],
    shadowSplits: [t('Shadow splits'), 'layers', { min: 0, max: 4 }],
    shadowTexSize: [t('Shadow resolution'), 'monitor', { min: 32, max: 2048, step: 32 }],
    shadowLogWeight: [
      t('Shadow distribution'),
      'sliders-horizontal',
      { min: 0.001, max: 0.999, step: 0.001, format: number(3) },
    ],
  },
  temperature: Object.fromEntries(
    [
      ['tempCurveDawn', t('Morning'), 'sunrise'],
      ['tempCurveNoon', t('Noon'), 'sun'],
      ['tempCurveDusk', t('Evening'), 'sunset'],
      ['tempCurveMidnight', t('Night'), 'moon'],
    ].map(([key, name, symbol]) => [key, [name, symbol, { min: -50, max: 50, format: number(0, ' °C') }]]),
  ),
};

const MOODS = [
  ['sun', t('Clear day'), { ToD: 0.02, rainDrops: 0, fogDensity: 0.0005, cloudCover: 0.15, windMag: 0 }],
  ['sunset', t('Sunset'), { ToD: 0.235, rainDrops: 0, fogDensity: 0.002, cloudCover: 0.5, windMag: 2 }],
  ['moon', t('Night'), { ToD: 0.5, rainDrops: 0, fogDensity: 0.0005, cloudCover: 0.1, windMag: 0 }],
  [
    'cloud-rain',
    t('Thunderstorm'),
    { ToD: 0.16, precipType: 'rain_medium', rainDrops: 9000, fogDensity: 0.008, cloudCover: 3, windMag: 14 },
  ],
  [
    'cloud-snow',
    t('Snow'),
    { ToD: 0.08, precipType: 'Snow_menu', rainDrops: 5000, fogDensity: 0.006, cloudCover: 2, windMag: 3 },
  ],
  ['cloud-fog', t('Fog'), { ToD: 0.78, rainDrops: 0, fogDensity: 0.06, cloudCover: 1, windMag: 0 }],
];

const DROPS = [
  { value: 'rain_medium', icon: 'cloud-rain', label: t('Rain') },
  { value: 'rain_drop', icon: 'droplets', label: t('Heavy drops') },
  { value: 'Snow_menu', icon: 'cloud-snow', label: t('Snow') },
];
const GRAVITIES = [
  { value: '0', icon: 'orbit', label: t('Weightless') },
  { value: '-1.62', icon: 'moon', label: t('Moon') },
  { value: '-3.71', icon: 'globe', label: t('Mars') },
  { value: '-9.81', icon: 'house', label: t('Earth') },
  { value: '-24.79', icon: 'arrow-down-to-line', label: t('Jupiter') },
];
const SPEEDS = [
  ['0.1', '¹⁄₁₀'],
  ['0.25', '¼'],
  ['0.5', '½'],
  ['1', '1×'],
  ['2', '2×'],
].map(([value, x]) => ({
  value,
  text: x,
  label: t('Speed {x}', { x }),
}));

// ---------------------------------------------------------------- Sending values

const SWITCHES = ['controlWeather', 'controlSun', 'controlGravity', 'controlSimSpeed', 'useTempCurve'];

// The game ignores a value unless the server is in charge of its topic. Returns the switch for that.
function switchFor(key) {
  if (SWITCHES.includes(key) || key === 'teleportTimeout') return null;
  if (/^(cloud|fog|rain|drop|precip|wind)/.test(key)) return 'controlWeather';
  if (key.startsWith('tempCurve')) return 'useTempCurve';
  if (key === 'gravityRate') return 'controlGravity';
  if (key === 'simSpeed') return 'controlSimSpeed';
  return 'controlSun';
}

async function send(key, value) {
  const needed = switchFor(key);
  if (needed && live.game?.env[needed] === false && !(await command('CEISetEnv', [needed, true])))
    return false;
  return command('CEISetEnv', [key, value]);
}

const reset = (key, done = t('Reset done')) => command('CEISetEnv', [key, 'default'], done);

// ---------------------------------------------------------------- Time of day: CEI counts from 0 to 1, starting at noon

const hourOf = timeOfDay => (timeOfDay * 24 + 12) % 24;
const timeOfDay = hour => ((hour + 12) % 24) / 24;

function clock(hour) {
  const minutes = Math.round(hour * 60) % 1440;
  const two = n => String(n).padStart(2, '0');
  return `${two(Math.floor(minutes / 60))}:${two(minutes % 60)}`;
}

// What the picture needs to know about the weather in the game
function pictureOf(env) {
  const falling = Math.min(1, Math.sqrt(env.rainDrops / 12000));
  const isSnow = env.precipType === 'Snow_menu';
  return {
    rain: isSnow ? 0 : falling,
    snow: isSnow ? falling : 0,
    fog: Math.min(1, env.fogDensity * 14),
    cloud: Math.min(3, env.cloudCover),
    wind: env.windMag,
  };
}

export default {
  id: 'sky',
  title: t('Sky'),
  icon: 'cloud-sun',
  mount(root) {
    const right = can('sky');
    const controls = {}; // by key, each with set(value)
    const addSlider = (key, [name, symbol, range]) => {
      controls[key] = slider(name, { icon: symbol, ...range, right }, value => send(key, value));
      return controls[key];
    };
    const addToggle = (key, name, symbol) => {
      const el = toggle(name, on => send(key, on), { icon: symbol, right });
      const others = controls[key]; // two tabs may show the same switch
      controls[key] = {
        set(value) {
          others?.set(value);
          el.set(value);
        },
      };
      return el;
    };
    const resetButton = (key, name) =>
      right && hold(iconButton('undo-2', name, null, 'small'), () => reset(key));
    const slidersOf = tab =>
      h(
        'div.opts',
        {},
        Object.entries(SLIDERS[tab]).map(([key, spec]) => addSlider(key, spec)),
      );
    const lead = (...children) => h('div.lead', {}, ...children);

    const time = h('span.time');
    const sendHour = newestOnly(hour => send('ToD', Number(timeOfDay(hour).toFixed(4))));
    const glow = h('i.skyglow', { 'aria-hidden': 'true' });
    let draggedAt = 0;
    const scene = skyScene(
      hour => {
        draggedAt = Date.now();
        text(time, clock(hour));
        sendHour(hour);
      },
      colour => {
        glow.style.backgroundColor = colour;
      },
    );

    const run = iconButton(
      'play',
      t('Let time run'),
      () => send('timePlay', !live.game?.env.timePlay),
      'glass',
    );
    const resetAll = iconButton('undo-2', t('Reset everything'), null, 'glass');
    hold(resetAll, () => reset('all', t('Everything is back to default')));
    resetAll.hidden = !right;
    run.disabled = !right;

    let busy = false; // with one of the moods
    const sendAll = async values => {
      for (const [key, value] of Object.entries(values)) if (!(await send(key, value))) return;
    };
    const moods = MOODS.map(([symbol, name, values]) => {
      const button = iconButton(
        symbol,
        name,
        async () => {
          if (busy) return;
          busy = true;
          await turnDuring(button.querySelector('.i'), sendAll(values));
          busy = false;
        },
        'glass',
      );
      button.disabled = !right;
      return button;
    });

    const drops = segment(DROPS, value => send('precipType', value), { label: t('Kind'), right });
    const gravity = segment(GRAVITIES, value => send('gravityRate', Number(value)), {
      label: t('Gravity'),
      right,
    });
    const speed = segment(SPEEDS, value => send('simSpeed', Number(value)), {
      label: t('Game speed'),
      right,
    });

    const byServer = t('Set by the server');
    const resetSun = () => resetButton('allSun', t('Reset sun and light'));
    const resetWeather = () => resetButton('allWeather', t('Reset weather'));
    const panel = (...children) => h('section.panel', {}, ...children);
    const views = [
      {
        id: 'time',
        icon: 'sun',
        label: t('Time'),
        el: panel(lead(addToggle('controlSun', byServer, 'lock'), resetSun()), slidersOf('time')),
      },
      {
        id: 'weather',
        icon: 'cloud-rain',
        label: t('Weather'),
        el: panel(
          lead(addToggle('controlWeather', byServer, 'lock'), drops, resetWeather()),
          slidersOf('weather'),
        ),
      },
      {
        id: 'clouds',
        icon: 'cloudy',
        label: t('Clouds'),
        el: panel(lead(addToggle('controlWeather', byServer, 'lock'), resetWeather()), slidersOf('clouds')),
      },
      {
        id: 'light',
        icon: 'aperture',
        label: t('Light'),
        el: panel(lead(addToggle('controlSun', byServer, 'lock'), resetSun()), slidersOf('light')),
      },
      {
        id: 'physics',
        icon: 'orbit',
        label: t('Physics'),
        el: h(
          'div.duo',
          {},
          panel(
            lead(
              addToggle('controlGravity', t('Gravity'), 'orbit'),
              resetButton('gravityRate', t('Reset gravity')),
            ),
            gravity,
            addSlider('gravityRate', [
              t('Exact'),
              'arrow-down-to-line',
              { min: -50, max: 10, step: 0.01, format: number(2, ' m/s²') },
            ]),
          ),
          panel(
            lead(
              addToggle('controlSimSpeed', t('Game speed'), 'gauge'),
              resetButton('simSpeed', t('Reset speed')),
            ),
            speed,
            addSlider('teleportTimeout', [
              t('Pause between teleports'),
              'route',
              { min: 0, max: 60, format: number(0, ' ' + t('s')) },
            ]),
          ),
        ),
      },
      {
        id: 'temperature',
        icon: 'thermometer',
        label: t('Temperature'),
        el: panel(lead(addToggle('useTempCurve', byServer, 'lock')), slidersOf('temperature')),
      },
    ];

    root.append(
      h(
        'section.sky',
        {},
        scene.el,
        h('div.skytop', {}, time, h('span.space'), resetAll, run),
        h('div.moods', {}, moods),
      ),
      glow,
      tabs('sky', views),
      ...views.map(view => view.el),
    );

    return {
      destroy: scene.destroy,
      update() {
        root.classList.toggle('dead', !live.game);
        if (!live.game) return;
        const { env } = live.game;
        for (const [key, control] of Object.entries(controls)) control.set(env[key]);
        drops.set(env.precipType);
        gravity.set(String(env.gravityRate));
        speed.set(String(env.simSpeed));

        const picture = pictureOf(env);
        const settled = !scene.isDragging() && Date.now() - draggedAt > 2500;
        if (settled) {
          picture.hour = hourOf(env.ToD);
          text(time, clock(picture.hour));
        }
        scene.set(picture);
        scene.el.setAttribute('aria-valuetext', time.textContent);

        const tip = env.timePlay ? t('Stop time') : t('Let time run');
        setIcon(run, env.timePlay ? 'square' : 'play');
        run.classList.toggle('on', env.timePlay);
        run.setAttribute('data-tip', tip);
        run.setAttribute('aria-label', tip);
      },
    };
  },
};
