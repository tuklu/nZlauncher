// The scroll story on the front page. Every picture of him is a frame of a film, and the page picks the frame.
const story = document.querySelector(".story");
const part = (name) => story.querySelector(name);
const [stage, sun, night, title, hint, caption, second, panel, actor, hoop, done] =
  [".stage", ".sun", ".night", ".title", ".hint", ".caption", ".second", ".window", ".actor", ".hoop", ".done"].map(part);
const typed = panel.querySelector("b"), results = panel.querySelector("ul");
const [first, last] = document.querySelectorAll(".road img");
const ask = document.querySelector(".ask");
const phone = matchMedia("(max-width: 44rem)");

const FILMS = { throw: 32, ride: 36 };
const SCALE = 10.3 / 8.6; // the ride is filmed from further back
const CAUGHT = .64 + .32 * 9.5 / 35; // from frame 10 of the ride the ring is in the picture

// how far p is from a to b, eased, 0 to 1
function during(p, a, b) {
  const t = Math.max(0, Math.min(1, (p - a) / (b - a)));
  return t * t * (3 - 2 * t);
}
const steady = (p, a, b) => Math.max(0, Math.min(1, (p - a) / (b - a)));
const between = (from, to, t) => from + (to - from) * t;

// ---- the films: every fourth frame first, so there is something to show soon
const frames = { throw: [], ride: [] };
async function load(film) {
  const wanted = [...Array(FILMS[film]).keys()].filter((i) => !phone.matches || i % 2 === 0);
  const order = [...wanted.filter((i) => i % 4 === 0), ...wanted.filter((i) => i % 4 !== 0)];
  const next = async () => {
    for (let i = order.shift(); i !== undefined; i = order.shift()) {
      const picture = new Image();
      picture.src = `art/${film}/${String(i).padStart(2, "0")}.webp`;
      try { await picture.decode(); } catch { continue; }
      frames[film][i] = picture;
      wake();
    }
  };
  await Promise.all([next(), next(), next(), next()]);
}

function show(canvas, film, at) {
  const wanted = Math.round(at);
  let best;
  for (const i of frames[film].keys()) {
    if (frames[film][i] && (best === undefined || Math.abs(i - wanted) < Math.abs(best - wanted))) best = i;
  }
  const now = film + best;
  if (best === undefined || canvas.dataset.now === now) return;
  const pen = canvas.getContext("2d");
  pen.clearRect(0, 0, canvas.width, canvas.height);
  pen.drawImage(frames[film][best], 0, 0, canvas.width, canvas.height);
  canvas.dataset.now = now;
  canvas.classList.add("ready");
}

// ---- the launcher: what it really answers as "my eyes hurt" is typed
const web = (text) => ["search", `Search web: ${text}`, "fallback"];
const light = ["moon", "Nightlight On", "off · 4000 K"], bin = ["bin", "Empty the Trash", "system"];
const player = ["play", "Media Player", "app"], memory = ["chip", "Memory Use", "system"];
function answers(text) {
  if (!text) return [["window", "Files", "app"], ["window", "Terminal", "app"], player];
  if (text === "m") return [player, memory];
  if (text.length < 7) return [bin, player, memory];
  if (text.length < 10) return [web(text.trim()), bin];
  return [light, web(text)];
}
function type(text) {
  if (typed.textContent === text && results.children.length) return;
  typed.textContent = text;
  results.innerHTML = answers(text).map(([icon, name, note]) => `<li><svg><use href="#${icon}"/></svg>${name}<small>${note}</small></li>`).join("");
}
const WORDS = "my eyes hurt";

function draw(p) {
  const wide = stage.clientWidth, high = stage.clientHeight, small = phone.matches;
  const size = actor.offsetWidth, floor = high - (actor.offsetTop + actor.offsetHeight);

  sun.style.transform = `translateY(${-p * high * .3}px) scale(${1 + p * .5})`;
  title.style.transform = `translateY(${-during(p, .03, .13) * high * .8}px)`;
  hint.style.opacity = 1 - during(p, 0, .03);

  // he steps aside, throws, waits, then jumps on his wheels and rides to the middle
  const riding = p >= .64;
  const aside = during(p, .05, .16), ride = during(p, .75, .90), jump = Math.sin(Math.PI * steady(p, .672, .75));
  const x = between(-aside * wide * (small ? .06 : .29), 0, ride);
  const grown = between(1 + aside * (small ? -.18 : .10), small ? 1 : .94, ride) * (riding ? SCALE : 1);
  const bob = riding ? Math.sin(p * 90) * high * .012 * ride : 0;
  const y = (riding ? size * between(.09, small ? -.10 : -.01, ride) : 0) - jump * high * .12 + bob + (small ? 0 : (1 - aside) * (1 - ride) * high * .09);
  const lean = riding ? jump * -7 + (1 - ride) * ride * 24 : 0;
  actor.style.transform = `translate(${x}px, ${y}px) rotate(${lean}deg) scale(${grown})`;
  if (riding) show(actor.firstElementChild, "ride", steady(p, .64, .96) * (FILMS.ride - 1));
  else show(actor.firstElementChild, "throw", steady(p, .015, .30) * (FILMS.throw - 1));
  // a point of the picture, on the stage
  const spot = (left, top) => {
    const a = (left - .5) * size * grown, b = (top - 1) * size * grown, turn = lean * Math.PI / 180;
    return [wide / 2 + x + a * Math.cos(turn) - b * Math.sin(turn), high - floor + y + a * Math.sin(turn) + b * Math.cos(turn)];
  };

  // the ring leaves his hand, opens into the launcher, shuts again and flies back
  const box = { x: panel.offsetLeft, y: panel.offsetTop, w: panel.offsetWidth, h: panel.offsetHeight };
  const open = during(p, .285, .38) * (1 - during(p, .63, .70));
  const closed = box.h * .55, across = between(closed, Math.hypot(box.w, box.h) * 1.12, open);
  const back = p > .5;
  const fly = back ? 1 - during(p, .69, CAUGHT) : during(p, .205, .29);
  const [handX, handY] = back ? spot(.661, .34) : spot(.75, .415);
  const inHand = (back ? 1.27 / 10.3 : 1.27 / 8.6) * size * grown;
  hoop.style.opacity = (p > .205 && p < CAUGHT) ? 1 - during(open, .75, 1) : 0;
  const lift = Math.sin(Math.PI * fly) * high * .16;
  hoop.style.transform = `translate(${between(handX, box.x, fly)}px, ${between(handY, box.y, fly) - lift}px) rotate(${p * 2600}deg) scale(${between(inHand, across, fly) / 1000 * 1.09})`;
  panel.style.clipPath = `circle(${open > 0 ? across * .46 : 0}px)`;
  panel.style.visibility = open > 0 ? "visible" : "hidden";
  type(WORDS.slice(0, Math.round(steady(p, .39, .48) * WORDS.length)));
  results.classList.toggle("go", p > .575);

  caption.style.opacity = during(p, .36, .39) * (1 - during(p, .47, .485));
  second.style.opacity = during(p, .49, .505) * (1 - during(p, .59, .61));
  for (const [words, from] of [[caption, .36], [second, .485]]) words.style.transform = `translateY(${(1 - during(p, from, from + .03)) * 40}px)`;
  const dim = during(p, .59, .65);
  night.style.opacity = dim;
  done.style.opacity = during(p, .75, .79);
  done.style.transform = `translateY(${(1 - during(p, .75, .80)) * 60}px)`;
  document.body.classList.toggle("dark", dim > .5 && story.getBoundingClientRect().bottom > 40);
}

// two fire wheels roll over the page, turning as far as they travel
function roll() {
  const box = ask.getBoundingClientRect();
  const t = steady(innerHeight - box.top, 0, innerHeight + box.height * .5);
  const r = first.offsetWidth * .19; // the rim, without its flames
  [[first, 0], [last, first.offsetWidth * .72]].forEach(([wheel, behind]) => {
    const x = between(-first.offsetWidth * 1.9, innerWidth + first.offsetWidth, t) + behind;
    wheel.style.transform = `translateX(${x}px) rotate(${x / r}rad)`;
  });
}

let at = 0, awake = false, moving = false;
function wake() {
  if (!moving) return;
  if (!awake) { awake = true; requestAnimationFrame(tick); }
}
function tick() {
  const goal = steady(-story.getBoundingClientRect().top, 0, story.offsetHeight - innerHeight);
  at += (goal - at) * .16; // he runs after the scroll instead of jumping with it
  if (Math.abs(goal - at) < .0004) at = goal;
  draw(at);
  roll();
  document.body.classList.toggle("past", story.getBoundingClientRect().bottom < 80);
  if (at === goal) awake = false;
  else requestAnimationFrame(tick);
}

type(WORDS);
if (!matchMedia("(prefers-reduced-motion: reduce)").matches) {
  moving = true;
  addEventListener("scroll", wake, { passive: true });
  addEventListener("resize", wake);
  wake();
  load("throw").then(() => load("ride"));
}
