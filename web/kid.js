// The head is 15 renders, five turns by three nods: show the one nearest to where he should look.
const turns = 5, nods = 3;

export function lookAt(kid, x, y) {
  const box = kid.getBoundingClientRect();
  const across = (x - box.left - box.width / 2) / Math.max(260, box.width);
  const down = (y - box.top - box.height / 2) / Math.max(260, box.height);
  const step = (value, count) => Math.round((Math.max(-1, Math.min(1, value)) + 1) / 2 * (count - 1));
  kid.firstElementChild.style.backgroundPosition =
    `${step(across, turns) / (turns - 1) * 100}% ${step(down, nods) / (nods - 1) * 100}%`;
}

for (const kid of document.querySelectorAll(".kid")) {
  addEventListener("pointermove", (event) => { if (event.pointerType === "mouse") lookAt(kid, event.clientX, event.clientY); }, { passive: true });
}

document.addEventListener("click", async (event) => {
  const button = event.target.closest(".command button");
  if (!button) return;
  const code = button.previousElementSibling;
  try {
    await navigator.clipboard.writeText(code.textContent);
    button.textContent = "Copied";
  } catch {
    getSelection().selectAllChildren(code);
    button.textContent = "Ctrl+C";
  }
  setTimeout(() => { button.textContent = "Copy"; }, 1800);
});
