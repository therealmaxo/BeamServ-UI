// The coloured mark on the dots below a list. It stretches to the next dot like a drop, and its back follows:
// both ends hang on springs of their own, the one in front on a stiffer one.
import { calm, instant } from './motion.js';

const AHEAD = { pull: 520, brake: 29 };
const BEHIND = { pull: 135, brake: 19 };
const THINNEST = 0.55; // of its height, when it is stretched the most
const STEP = 1 / 240; // seconds between two calculations

export function pageMark(el) {
  let ends = null; // where the left and the right end are: { at, speed }
  let goal = [0, 0];
  let restWidth = 1;
  let goesRight = true;
  let frame = 0;
  let before = 0;

  function paint() {
    const [left, right] = ends;
    const width = Math.max(4, right.at - left.at);
    const stretch = Math.max(1, width / restWidth);
    el.style.width = width + 'px';
    el.style.transform = `translateX(${left.at}px) scaleY(${Math.max(THINNEST, stretch ** -0.4)})`;
  }

  function advance(seconds) {
    ends.forEach((end, i) => {
      const { pull, brake } = (i === 1) === goesRight ? AHEAD : BEHIND;
      end.speed += ((goal[i] - end.at) * pull - end.speed * brake) * seconds;
      end.at += end.speed * seconds;
    });
  }

  function tick(now) {
    let passed = Math.min(0.05, (now - before) / 1000);
    before = now;
    for (; passed > 0; passed -= STEP) advance(Math.min(STEP, passed));
    const rests = ends.every((end, i) => Math.abs(goal[i] - end.at) < 0.1 && Math.abs(end.speed) < 2);
    if (rests) ends.forEach((end, i) => Object.assign(end, { at: goal[i], speed: 0 }));
    paint();
    frame = rests ? 0 : requestAnimationFrame(tick);
  }

  function stop() {
    cancelAnimationFrame(frame);
    frame = 0;
  }

  return {
    // Goes to a place, or stands there at once
    go(left, width, glides) {
      restWidth = width;
      const right = left + width;
      if (!ends || !glides || calm || instant) {
        stop();
        goal = [left, right];
        ends = goal.map(at => ({ at, speed: 0 }));
        paint();
        return;
      }
      if (goal[0] === left && goal[1] === right && frame) return;
      goal = [left, right];
      goesRight = left + right >= ends[0].at + ends[1].at;
      if (frame) return;
      before = performance.now();
      frame = requestAnimationFrame(tick);
    },

    // Between two places while a finger moves the pages: part is 0 at the first one and 1 at the second
    between(from, to, width, part) {
      stop();
      restWidth = width;
      const ahead = 1 - (1 - part) ** 2.4;
      const behind = part ** 2.4;
      const right = to > from;
      const at = share => from + (to - from) * share;
      ends = [at(right ? behind : ahead), at(right ? ahead : behind) + width].map(at => ({ at, speed: 0 }));
      goal = ends.map(end => end.at);
      paint();
    },
  };
}
