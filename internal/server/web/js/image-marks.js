/**
 * Drawing on an image in the preview, to point the agent at something: a
 * pen, an arrow and a box, in a few colours.
 *
 * Marks are kept as shapes on the attachment they're for, next to the image
 * as it was, so they can be changed or cleared until the message is sent.
 * What is sent is the image with the marks on it, and a note that says they
 * are the user's and where they are (imageMarksNote).
 */

const MARK_COLOURS = [
  { name: "red", value: "#ff3b30" },
  { name: "yellow", value: "#ffcc00" },
  { name: "blue", value: "#0a84ff" },
];

const imageMarks = {
  tool: "pen",
  colour: "red",
  /** What the open preview shows: its attachment (null for a sent image), the image as it was, and its marks. */
  target: null,
  original: null,
  marks: [],
  undone: [],
  changed: false,
  drawing: null,
  /** Set while the click that ends a drag is on its way, so it doesn't close the preview. */
  justDrew: false,
};

/** A mark's line, as thick for a phone screenshot as for a wide one once each is seen whole. */
function markWidth(width, height) {
  return Math.max(3, Math.max(width, height) * 0.0075);
}

/**
 * Draw marks on a canvas the image's own size. Each has a white edge, so a
 * red box shows on a red button too.
 */
function drawMarks(ctx, marks, width, height) {
  const line = markWidth(width, height);
  ctx.lineCap = "round";
  ctx.lineJoin = "round";
  for (const mark of marks) {
    const path = new Path2D();
    const pts = mark.points;
    const first = pts[0];
    const last = pts[pts.length - 1];
    if (mark.tool === "box") {
      path.rect(Math.min(first.x, last.x), Math.min(first.y, last.y), Math.abs(last.x - first.x), Math.abs(last.y - first.y));
    } else if (mark.tool === "arrow") {
      const angle = Math.atan2(last.y - first.y, last.x - first.x);
      const head = Math.min(line * 5, Math.hypot(last.x - first.x, last.y - first.y) * 0.6);
      path.moveTo(first.x, first.y);
      path.lineTo(last.x, last.y);
      for (const side of [-1, 1]) {
        path.moveTo(last.x, last.y);
        path.lineTo(last.x - head * Math.cos(angle + side * 0.5), last.y - head * Math.sin(angle + side * 0.5));
      }
    } else {
      // Curves through the middle of each step, so a quick stroke isn't a run of corners.
      path.moveTo(first.x, first.y);
      for (let i = 1; i < pts.length - 1; i++) {
        path.quadraticCurveTo(pts[i].x, pts[i].y, (pts[i].x + pts[i + 1].x) / 2, (pts[i].y + pts[i + 1].y) / 2);
      }
      path.lineTo(last.x, last.y);
    }
    ctx.strokeStyle = "rgba(255, 255, 255, 0.9)";
    ctx.lineWidth = line * 1.7;
    ctx.stroke(path);
    ctx.strokeStyle = MARK_COLOURS.find((c) => c.name === mark.colour)?.value || MARK_COLOURS[0].value;
    ctx.lineWidth = line;
    ctx.stroke(path);
  }
}

function redrawMarks() {
  const canvas = els.imagePreviewMarks;
  const img = els.imagePreviewImg;
  if (!canvas || !img?.naturalWidth) return;
  if (canvas.width !== img.naturalWidth || canvas.height !== img.naturalHeight) {
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
  }
  const ctx = canvas.getContext("2d");
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  const marks = imageMarks.drawing ? [...imageMarks.marks, imageMarks.drawing] : imageMarks.marks;
  drawMarks(ctx, marks, canvas.width, canvas.height);
}

function syncMarkTools() {
  const bar = els.imageMarkBar;
  if (!bar) return;
  bar.querySelectorAll("[data-mark-tool]").forEach((btn) => {
    btn.setAttribute("aria-pressed", btn.dataset.markTool === imageMarks.tool ? "true" : "false");
  });
  bar.querySelectorAll("[data-mark-colour]").forEach((btn) => {
    btn.setAttribute("aria-pressed", btn.dataset.markColour === imageMarks.colour ? "true" : "false");
  });
  const any = imageMarks.marks.length > 0;
  els.imageMarkUndo.disabled = !any;
  els.imageMarkClear.disabled = !any;
  els.imageMarkHint?.classList.toggle("hidden", any);
  // A sent image can't change: its marked copy goes with the next message.
  els.imageMarkDone.textContent = imageMarks.target ? "Done" : "Add to message";
  els.imageMarkDone.disabled = !imageMarks.target && !any;
}

/** Start on an item of the preview: its image as it was, with the marks it already has. */
function openImageMarks(item) {
  const target = item.target || null;
  Object.assign(imageMarks, {
    target,
    original: target?.unmarked || { dataUrl: item.src, mimeType: target?.mimeType || /^data:([^;,]+)/.exec(item.src)?.[1] || "" },
    marks: [...(target?.marks || [])],
    undone: [],
    changed: false,
    drawing: null,
  });
  syncMarkTools();
  return imageMarks.original.dataUrl;
}

/** The image with its marks on it, small enough to attach. */
function markedImage(img, marks, mimeType) {
  const canvas = document.createElement("canvas");
  canvas.width = img.naturalWidth;
  canvas.height = img.naturalHeight;
  const ctx = canvas.getContext("2d");
  const jpeg = mimeType === "image/jpeg";
  if (jpeg) {
    ctx.fillStyle = "#ffffff";
    ctx.fillRect(0, 0, canvas.width, canvas.height);
  }
  ctx.drawImage(img, 0, 0);
  drawMarks(ctx, marks, canvas.width, canvas.height);
  let dataUrl = canvas.toDataURL(jpeg ? "image/jpeg" : "image/png", 0.92);
  // A photo saved as PNG can pass the 5 MB an attachment may have.
  if (dataUrl.length * 0.75 > 5 * 1024 * 1024) dataUrl = canvas.toDataURL("image/jpeg", 0.88);
  return { dataUrl, mimeType: dataUrl.slice(5, dataUrl.indexOf(";")) };
}

/** Where each mark is, in words, as shares of the image from its left and top edges. */
function describeMarks(marks, width, height) {
  const pct = (v, of) => `${Math.max(0, Math.min(100, Math.round((v / of) * 100)))}%`;
  return marks.map((mark) => {
    const xs = mark.points.map((p) => p.x);
    const ys = mark.points.map((p) => p.y);
    const last = mark.points[mark.points.length - 1];
    if (mark.tool === "arrow") return `a ${mark.colour} arrow pointing at ${pct(last.x, width)} across, ${pct(last.y, height)} down`;
    const kind = mark.tool === "box" ? "box around" : "pen line over";
    return `a ${mark.colour} ${kind} ${pct(Math.min(...xs), width)} to ${pct(Math.max(...xs), width)} across, ${pct(Math.min(...ys), height)} to ${pct(Math.max(...ys), height)} down`;
  });
}

/**
 * Keep what was drawn. An attachment is changed in place; a sent image's
 * marked copy is attached to the next message. Closing the preview keeps the
 * marks too: losing a drawing, and sending the image without it, is worse
 * than a mark to undo.
 */
function keepImageMarks() {
  if (!imageMarks.changed) return;
  imageMarks.changed = false;
  const img = els.imagePreviewImg;
  if (!img?.naturalWidth) return;
  const { marks, original } = imageMarks;
  const item = imagePreviewState.items[imagePreviewState.index];
  if (!item) return;
  if (marks.length === 0 && !imageMarks.target) return;

  let next;
  try {
    next = marks.length
      ? { ...markedImage(img, marks, original.mimeType), marks: [...marks], unmarked: original, marksAt: describeMarks(marks, img.naturalWidth, img.naturalHeight) }
      : { ...original, marks: undefined, unmarked: undefined, marksAt: undefined };
  } catch (error) {
    showToast(`Couldn't keep the drawing: ${error.message}`, "error");
    return;
  }
  if (imageMarks.target) {
    Object.assign(imageMarks.target, next);
    renderImageChips();
    updateComposerSendState();
  } else {
    const name = (item.caption || "image").replace(/\.[a-z0-9]+$/i, "");
    const copy = { filename: `${name}-marked.${next.mimeType === "image/jpeg" ? "jpg" : "png"}`, ...next };
    addImageChip(copy);
    item.target = copy;
    imageMarks.target = copy;
    showToast("Added the marked image to your message", "success", { duration: 2500 });
  }
  item.src = next.dataUrl;
  const thumb = els.imagePreviewThumbs?.querySelector(`.image-preview-thumb[data-index="${imagePreviewState.index}"] img`);
  if (thumb) thumb.src = item.src;
}

/** What the model is told about the marks on a message's images, which it gets in this order. */
function imageMarksNote(images) {
  const lines = (images || [])
    .map((img, i) => (img.marksAt?.length ? `- image ${i + 1}${img.filename ? ` (${img.filename})` : ""}: ${img.marksAt.join("; ")}` : ""))
    .filter(Boolean);
  if (!lines.length) return "";
  return (
    "I drew on the attached image to point at what I mean. The coloured marks with white edges are mine, not part of the picture: " +
    "look at what they point at or go around, and don't copy the marks themselves.\n" +
    `${lines.join("\n")}\n\n`
  );
}

function undoImageMark() {
  if (!imageMarks.marks.length) return;
  imageMarks.undone.push(imageMarks.marks.pop());
  imageMarks.changed = true;
  redrawMarks();
  syncMarkTools();
}

function redoImageMark() {
  if (!imageMarks.undone.length) return;
  imageMarks.marks.push(imageMarks.undone.pop());
  imageMarks.changed = true;
  redrawMarks();
  syncMarkTools();
}

function initImageMarks() {
  const canvas = els.imagePreviewMarks;
  const bar = els.imageMarkBar;
  if (!canvas || !bar) return;

  bar.querySelectorAll("[data-mark-colour]").forEach((btn) => {
    const colour = MARK_COLOURS.find((c) => c.name === btn.dataset.markColour);
    btn.style.setProperty("--mark-colour", colour?.value || "");
  });
  bar.addEventListener("click", (event) => {
    const btn = event.target.closest("button");
    if (!btn) return;
    if (btn.dataset.markTool) imageMarks.tool = btn.dataset.markTool;
    if (btn.dataset.markColour) imageMarks.colour = btn.dataset.markColour;
    syncMarkTools();
  });
  els.imageMarkUndo.addEventListener("click", undoImageMark);
  els.imageMarkClear.addEventListener("click", () => {
    // Redo brings them back in the order they were drawn.
    imageMarks.undone = [...imageMarks.marks].reverse();
    imageMarks.marks = [];
    imageMarks.changed = true;
    redrawMarks();
    syncMarkTools();
  });

  els.imagePreviewImg?.addEventListener("load", redrawMarks);

  const at = (event) => {
    const box = canvas.getBoundingClientRect();
    const inside = (v, max) => Math.max(0, Math.min(max, v));
    return {
      x: inside(((event.clientX - box.left) / box.width) * canvas.width, canvas.width),
      y: inside(((event.clientY - box.top) / box.height) * canvas.height, canvas.height),
    };
  };
  canvas.addEventListener("pointerdown", (event) => {
    if (event.button !== 0 || imageMarks.drawing || !els.imagePreviewImg?.naturalWidth) return;
    event.preventDefault();
    canvas.setPointerCapture(event.pointerId);
    imageMarks.drawing = { tool: imageMarks.tool, colour: imageMarks.colour, points: [at(event)] };
  });
  canvas.addEventListener("pointermove", (event) => {
    const mark = imageMarks.drawing;
    if (!mark) return;
    if (mark.tool === "pen") {
      for (const e of event.getCoalescedEvents?.() || []) mark.points.push(at(e));
    } else {
      mark.points.length = 1;
    }
    mark.points.push(at(event));
    redrawMarks();
  });
  const finish = (event) => {
    const mark = imageMarks.drawing;
    if (!mark) return;
    imageMarks.drawing = null;
    if (event.type === "pointerup") {
      imageMarks.justDrew = true;
      setTimeout(() => (imageMarks.justDrew = false), 0);
      // A click, or a slip of the hand, isn't a mark.
      const scale = canvas.width / (canvas.getBoundingClientRect().width || 1);
      const first = mark.points[0];
      if (mark.points.some((p) => Math.hypot(p.x - first.x, p.y - first.y) >= 5 * scale)) {
        imageMarks.marks.push(mark);
        imageMarks.undone = [];
        imageMarks.changed = true;
      }
    }
    redrawMarks();
    syncMarkTools();
  };
  canvas.addEventListener("pointerup", finish);
  canvas.addEventListener("pointercancel", finish);

  els.imagePreviewDialog?.addEventListener("keydown", (event) => {
    if (!(event.metaKey || event.ctrlKey) || event.altKey || event.key.toLowerCase() !== "z") return;
    event.preventDefault();
    if (event.shiftKey) redoImageMark();
    else undoImageMark();
  });
}
