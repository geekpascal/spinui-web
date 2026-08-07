// Minimal DOM helpers shared by ui/ modules.

export function el(tag, className, text) {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text !== undefined) node.textContent = text;
  return node;
}

export function on(node, event, handler) {
  node.addEventListener(event, handler);
  return node;
}
