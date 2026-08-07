// ============================================================================
// board-v0.js — ABANDONED PROTOTYPE. DO NOT WIRE IN. DO NOT COPY.
//
// The intern's first attempt at the board (single file, jQuery-era habits,
// its own storage key). It "mostly worked" except when it didn't: deletes
// desynced the view, two cards could share an id, and nothing persisted on
// move. Kept for archaeology — see README > A word on prototype/.
// ============================================================================

var boardData = [];
var nextId = 1;

function saveBoard() {
  localStorage.setItem("kanban_v0_prototype", JSON.stringify(boardData));
}

function loadBoard() {
  boardData = JSON.parse(localStorage.getItem("kanban_v0_prototype")) || [];
}

function addCardV0(title) {
  // BUG (never fixed): after a delete, nextId can collide with a live card.
  boardData.push({ id: nextId++, title: title, col: 0, desc: "" });
  saveBoard();
  drawAll();
}

function deleteCardV0(id) {
  for (var i = 0; i < boardData.length; i++) {
    if (boardData[i].id == id) boardData.splice(i, 1);
  }
  // BUG (never fixed): forgot saveBoard() here half the time.
  drawAll();
}

function moveCardV0(id, dir) {
  for (var i = 0; i < boardData.length; i++) {
    if (boardData[i].id == id) boardData[i].col += dir;
  }
  // BUG (never fixed): no save — moves vanished on refresh.
  drawAll();
}

function drawAll() {
  document.getElementById("board").innerHTML = "";
  for (var c = 0; c < 3; c++) {
    var col = document.createElement("div");
    col.className = "col";
    col.innerHTML = "<h2>" + ["TODO", "DOING", "DONE"][c] + "</h2>";
    for (var i = 0; i < boardData.length; i++) {
      if (boardData[i].col == c) {
        col.innerHTML += "<div class='card'>" + boardData[i].title + "</div>";
      }
    }
    document.getElementById("board").appendChild(col);
  }
}

loadBoard();
drawAll();
