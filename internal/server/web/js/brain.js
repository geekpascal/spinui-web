/**
 * brain.js — the Brain panel: the project's .spinui/ docs and project skills.
 * Moved from app.js; uses app.js globals (els, currentProject, showToast…) at runtime.
 */
// ── Project Brain (.spinui/) ─────────────────────────────────────────────────
// Structured markdown blueprints for context, research, design DNA, asset DNA &
// assets, architecture, best practices, deliverables, and working notes.

const BRAIN_SKILLS_KEY = "__skills__";

let projectBrain = { docs: [], skills: [], projectSkillsCount: 0, filledCount: 0, totalCount: 8 };
let brainSelectedKey = "design";
let brainEditing = false;
let brainSkillEditor = null; // null | { mode: "create" | "edit", name, description, triggers, body }
let brainSkillPreview = null; // null | { name, scope, description, triggers, body, files }
let brainRefreshTimer = null;

function scheduleBrainPanelRefresh() {
  if (brainRefreshTimer) return;
  brainRefreshTimer = setTimeout(() => {
    brainRefreshTimer = null;
    void refreshBrain();
  }, 200);
}

async function refreshBrain() {
  if (!currentProject) {
    projectBrain = { docs: [], skills: [], projectSkillsCount: 0, filledCount: 0, totalCount: 8 };
    brainEditing = false;
    brainSkillEditor = null;
    brainSkillPreview = null;
    updateBrainBadge();
    if (activePanelTab === "brain") renderBrain();
    return;
  }
  try {
    const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
    const res = await fetch(`/api/brain?${params}`, { cache: "no-store" });
    if (res.ok) {
      const data = await res.json();
      const skillsList = Array.isArray(data.skills) ? data.skills : [];
      const projCount = Number.isFinite(Number(data.projectSkillsCount))
        ? Number(data.projectSkillsCount)
        : skillsList.filter((s) => s.scope === "project").length;
      projectBrain = {
        docs: Array.isArray(data.docs) ? data.docs : [],
        skills: skillsList,
        projectSkillsCount: projCount,
        filledCount: Number(data.filledCount) || 0,
        totalCount: Number(data.totalCount) || 8,
      };
      if (brainSelectedKey !== BRAIN_SKILLS_KEY && !projectBrain.docs.some((d) => d.spec?.key === brainSelectedKey)) {
        const firstFilled = projectBrain.docs.find((d) => d.exists);
        brainSelectedKey = firstFilled?.spec?.key || projectBrain.docs[0]?.spec?.key || "design";
      }
    }
  } catch {
    /* keep last snapshot on transient error */
  }
  updateBrainBadge();
  if (activePanelTab === "brain" && !brainEditing && !brainSkillEditor) renderBrain();
}

function updateBrainBadge() {
  const badge = els.brainBadge;
  if (!badge) return;
  const count = (projectBrain.filledCount || 0) + (projectBrain.projectSkillsCount || 0);
  badge.textContent = String(count);
  badge.classList.toggle("hidden", !count);
}

async function brainRequest(method, body) {
  const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
  const res = await fetch(`/api/brain?${params}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "Project brain request failed");
  return data;
}

async function brainSkillsRequest(method, body, extraQuery = "") {
  const params = new URLSearchParams({ session: currentSessionId, project: currentProject });
  const res = await fetch(`/api/brain/skills?${params}${extraQuery}`, {
    method,
    headers: { "Content-Type": "application/json" },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new Error(data.error || "Project skill request failed");
  return data;
}

function renderBrain() {
  const host = els.brainBody;
  if (!host) return;

  if (!currentProject) {
    host.innerHTML = `<div class="panel-empty">Open a project to inspect and edit its .spinui/ Project Brain (design, asset DNA, architecture, research, best practices, deliverables, and project skills).</div>`;
    return;
  }

  const docs = projectBrain.docs || [];
  const skillsList = projectBrain.skills || [];
  const projectSkills = skillsList.filter((s) => s.scope === "project");
  const globalSkills = skillsList.filter((s) => s.scope !== "project");
  const showingSkills = brainSelectedKey === BRAIN_SKILLS_KEY;
  const selected = showingSkills ? null : (docs.find((d) => d.spec?.key === brainSelectedKey) || docs[0]);
  if (!showingSkills && selected) brainSelectedKey = selected.spec.key;

  host.innerHTML = "";
  const view = document.createElement("div");
  view.className = "brain-view";

  // Top summary + skills strip
  const header = document.createElement("div");
  header.className = "brain-header";
  const summary = document.createElement("span");
  summary.className = "brain-summary";
  const skillCount = skillsList.length;
  summary.textContent = `${projectBrain.filledCount}/${projectBrain.totalCount} docs · ${projectSkills.length} project / ${skillCount} total ${skillCount === 1 ? "skill" : "skills"} · auto-injected every run`;
  header.appendChild(summary);

  if (skillCount > 0) {
    const skillStrip = document.createElement("div");
    skillStrip.className = "brain-skills-strip";
    for (const sk of skillsList) {
      const chip = document.createElement("button");
      chip.type = "button";
      chip.className = "brain-skill-chip" + (sk.scope === "project" ? " is-project" : "");
      chip.textContent = sk.name;
      chip.title = `${sk.scope === "project" ? "Project skill (.spinui/skills/)" : "Global skill"}: ${sk.description || ""}`;
      chip.addEventListener("click", () => {
        brainSelectedKey = BRAIN_SKILLS_KEY;
        brainEditing = false;
        brainSkillEditor = null;
        void openBrainSkillPreview(sk.name);
      });
      skillStrip.appendChild(chip);
    }
    header.appendChild(skillStrip);
  }
  view.appendChild(header);

  // Doc selector pills + Project Skills pill
  const pills = document.createElement("div");
  pills.className = "brain-pills";
  for (const d of docs) {
    const btn = document.createElement("button");
    btn.type = "button";
    btn.className =
      "brain-pill" +
      (d.exists ? " is-filled" : "") +
      (!showingSkills && d.spec.key === brainSelectedKey ? " active" : "");
    btn.title = `.spinui/${d.spec.filename} — ${d.spec.summary}`;
    const dot = document.createElement("span");
    dot.className = "brain-pill-dot";
    btn.appendChild(dot);
    const label = document.createElement("span");
    label.textContent = d.spec.title;
    btn.appendChild(label);
    if (d.checklistTotal > 0) {
      const progress = document.createElement("span");
      progress.className = "brain-pill-meta";
      progress.textContent = `${d.checklistDone}/${d.checklistTotal}`;
      btn.appendChild(progress);
    }
    btn.addEventListener("click", () => {
      brainSelectedKey = d.spec.key;
      brainEditing = false;
      brainSkillEditor = null;
      brainSkillPreview = null;
      renderBrain();
    });
    pills.appendChild(btn);
  }

  // Project Skills pill
  const skillsPill = document.createElement("button");
  skillsPill.type = "button";
  skillsPill.className =
    "brain-pill" +
    (projectSkills.length > 0 ? " is-filled" : "") +
    (showingSkills ? " active" : "");
  skillsPill.title = ".spinui/skills/ — Project-local reusable playbooks & installed skills";
  const skDot = document.createElement("span");
  skDot.className = "brain-pill-dot";
  skillsPill.appendChild(skDot);
  const skLabel = document.createElement("span");
  skLabel.textContent = "Skills";
  skillsPill.appendChild(skLabel);
  if (projectSkills.length > 0) {
    const skCount = document.createElement("span");
    skCount.className = "brain-pill-meta";
    skCount.textContent = String(projectSkills.length);
    skillsPill.appendChild(skCount);
  }
  skillsPill.addEventListener("click", () => {
    brainSelectedKey = BRAIN_SKILLS_KEY;
    brainEditing = false;
    renderBrain();
  });
  pills.appendChild(skillsPill);
  view.appendChild(pills);

  if (showingSkills) {
    view.appendChild(renderBrainSkillsCard(projectSkills, globalSkills));
    host.appendChild(view);
    return;
  }

  // Active doc pane
  if (selected) {
    const card = document.createElement("div");
    card.className = "brain-doc";

    const bar = document.createElement("div");
    bar.className = "brain-doc-bar";
    const meta = document.createElement("div");
    meta.className = "brain-doc-meta";
    const fileCode = document.createElement("code");
    fileCode.textContent = `.spinui/${selected.spec.filename}`;
    meta.appendChild(fileCode);
    const desc = document.createElement("span");
    desc.className = "brain-doc-desc";
    desc.textContent = selected.spec.summary;
    meta.appendChild(desc);
    bar.appendChild(meta);

    const actions = document.createElement("div");
    actions.className = "brain-doc-actions";
    if (!brainEditing) {
      if (!selected.exists) {
        const tmplBtn = document.createElement("button");
        tmplBtn.type = "button";
        tmplBtn.className = "memory-add-btn";
        tmplBtn.innerHTML = `<span class="codicon codicon-sparkle" aria-hidden="true"></span>Use template`;
        tmplBtn.addEventListener("click", async () => {
          try {
            await brainRequest("POST", { doc: selected.spec.key, action: "template" });
            showToast(`Seeded .spinui/${selected.spec.filename}`, "success");
            await refreshBrain();
            renderBrain();
          } catch (err) {
            showToast(err.message || "Could not seed template", "error");
          }
        });
        actions.appendChild(tmplBtn);
      }
      const editBtn = document.createElement("button");
      editBtn.type = "button";
      editBtn.className = "memory-add-btn";
      editBtn.innerHTML = `<span class="codicon codicon-edit" aria-hidden="true"></span>${selected.exists ? "Edit" : "Write"}`;
      editBtn.addEventListener("click", () => {
        brainEditing = true;
        renderBrain();
      });
      actions.appendChild(editBtn);

      if (selected.exists) {
        const delBtn = document.createElement("button");
        delBtn.type = "button";
        delBtn.className = "panel-icon-btn";
        delBtn.title = `Clear .spinui/${selected.spec.filename}`;
        delBtn.innerHTML = `<span class="codicon codicon-trash" aria-hidden="true"></span>`;
        delBtn.addEventListener("click", async () => {
          try {
            await brainRequest("DELETE", { doc: selected.spec.key });
            showToast(`Cleared .spinui/${selected.spec.filename}`, "success");
            await refreshBrain();
            renderBrain();
          } catch (err) {
            showToast(err.message || "Could not clear doc", "error");
          }
        });
        actions.appendChild(delBtn);
      }
    }
    bar.appendChild(actions);
    card.appendChild(bar);

    if (brainEditing) {
      const editor = document.createElement("div");
      editor.className = "brain-editor";
      const ta = document.createElement("textarea");
      ta.rows = 10;
      ta.value = selected.content || "";
      ta.placeholder = `Draft .spinui/${selected.spec.filename} in Markdown...`;
      editor.appendChild(ta);

      const edActions = document.createElement("div");
      edActions.className = "memory-editor-actions";
      const cancelBtn = document.createElement("button");
      cancelBtn.type = "button";
      cancelBtn.className = "cmd-inline cancel";
      cancelBtn.textContent = "Cancel";
      cancelBtn.addEventListener("click", () => {
        brainEditing = false;
        renderBrain();
      });
      const saveBtn = document.createElement("button");
      saveBtn.type = "button";
      saveBtn.className = "cmd-inline run";
      saveBtn.textContent = "Save";
      saveBtn.addEventListener("click", async () => {
        const val = ta.value.trim();
        if (!val) {
          showToast("Content cannot be empty", "error");
          return;
        }
        try {
          await brainRequest("PUT", { doc: selected.spec.key, content: val });
          brainEditing = false;
          showToast(`Saved .spinui/${selected.spec.filename}`, "success");
          await refreshBrain();
          renderBrain();
        } catch (err) {
          showToast(err.message || "Could not save doc", "error");
        }
      });
      edActions.appendChild(cancelBtn);
      edActions.appendChild(saveBtn);
      editor.appendChild(edActions);
      card.appendChild(editor);
      setTimeout(() => ta.focus(), 0);
    } else if (selected.exists) {
      const body = document.createElement("div");
      body.className = "brain-doc-body markdown-body";
      body.innerHTML = typeof renderMarkdown === "function"
        ? renderMarkdown(selected.content || "")
        : `<pre>${escapeHTML(selected.content || "")}</pre>`;
      card.appendChild(body);
    } else {
      const empty = document.createElement("div");
      empty.className = "memory-empty";
      empty.textContent = `Not drafted yet. Ask the agent to research and build this project (it writes .spinui/${selected.spec.filename} automatically), or click “Use template” to start it yourself.`;
      card.appendChild(empty);
    }
    view.appendChild(card);
  }

  host.appendChild(view);
}

async function openBrainSkillPreview(name) {
  try {
    const data = await brainSkillsRequest("GET", undefined, `&name=${encodeURIComponent(name)}`);
    brainSkillPreview = {
      ...(data.skill || { name }),
      body: data.body || "",
    };
    brainSkillEditor = null;
    renderBrain();
  } catch (err) {
    showToast(err.message || "Could not load skill", "error");
  }
}

async function openBrainSkillEditor(name) {
  try {
    const data = await brainSkillsRequest("GET", undefined, `&name=${encodeURIComponent(name)}`);
    const sk = data.skill || { name };
    brainSkillEditor = {
      mode: "edit",
      name: sk.name || name,
      description: sk.description || "",
      triggers: Array.isArray(sk.triggers) ? sk.triggers.join(", ") : "",
      body: data.body || "",
    };
    brainSkillPreview = null;
    renderBrain();
  } catch (err) {
    showToast(err.message || "Could not load skill for editing", "error");
  }
}

function renderBrainSkillsCard(projectSkills, globalSkills) {
  const card = document.createElement("div");
  card.className = "brain-doc";

  // Top bar
  const bar = document.createElement("div");
  bar.className = "brain-doc-bar";
  const meta = document.createElement("div");
  meta.className = "brain-doc-meta";
  const pathCode = document.createElement("code");
  pathCode.textContent = ".spinui/skills/";
  meta.appendChild(pathCode);
  const desc = document.createElement("span");
  desc.className = "brain-doc-desc";
  desc.textContent = "Project-local playbooks & skills auto-matched and loaded on demand with use_skill.";
  meta.appendChild(desc);
  bar.appendChild(meta);

  const actions = document.createElement("div");
  actions.className = "brain-doc-actions";
  if (!brainSkillEditor) {
    const newBtn = document.createElement("button");
    newBtn.type = "button";
    newBtn.className = "memory-add-btn";
    newBtn.innerHTML = `<span class="codicon codicon-add" aria-hidden="true"></span>New project skill`;
    newBtn.addEventListener("click", () => {
      brainSkillEditor = {
        mode: "create",
        name: "",
        description: "",
        triggers: "",
        body: "# Steps\n\n1. Read `.spinui/design.md` and `.spinui/arch.md` before starting.\n2. Follow this project's conventions...\n",
      };
      brainSkillPreview = null;
      renderBrain();
    });
    actions.appendChild(newBtn);
  }
  bar.appendChild(actions);
  card.appendChild(bar);

  // Create / Edit skill form
  if (brainSkillEditor) {
    const form = document.createElement("div");
    form.className = "brain-skill-form";

    const row = document.createElement("div");
    row.className = "brain-skill-form-row";

    const nameInput = document.createElement("input");
    nameInput.type = "text";
    nameInput.className = "brain-skill-input";
    nameInput.placeholder = "skill-name (e.g. brand-component-craft)";
    nameInput.value = brainSkillEditor.name || "";
    if (brainSkillEditor.mode === "edit") {
      nameInput.readOnly = true;
      nameInput.title = "Skill folder name";
    }

    const triggersInput = document.createElement("input");
    triggersInput.type = "text";
    triggersInput.className = "brain-skill-input";
    triggersInput.placeholder = "triggers (comma-separated, optional, e.g. modal, form, dashboard)";
    triggersInput.value = brainSkillEditor.triggers || "";

    row.append(nameInput, triggersInput);
    form.appendChild(row);

    const descInput = document.createElement("input");
    descInput.type = "text";
    descInput.className = "brain-skill-input";
    descInput.placeholder = "When should the agent use this skill? (1–2 sentences)";
    descInput.value = brainSkillEditor.description || "";
    form.appendChild(descInput);

    const bodyTa = document.createElement("textarea");
    bodyTa.className = "brain-skill-textarea";
    bodyTa.rows = 9;
    bodyTa.placeholder = "Markdown instructions loaded when the agent invokes use_skill...";
    bodyTa.value = brainSkillEditor.body || "";
    form.appendChild(bodyTa);

    const formActions = document.createElement("div");
    formActions.className = "memory-editor-actions";
    const cancelBtn = document.createElement("button");
    cancelBtn.type = "button";
    cancelBtn.className = "cmd-inline cancel";
    cancelBtn.textContent = "Cancel";
    cancelBtn.addEventListener("click", () => {
      brainSkillEditor = null;
      renderBrain();
    });
    const saveBtn = document.createElement("button");
    saveBtn.type = "button";
    saveBtn.className = "cmd-inline run";
    saveBtn.textContent = brainSkillEditor.mode === "edit" ? "Save changes" : "Create skill";
    saveBtn.addEventListener("click", async () => {
      const name = nameInput.value.trim();
      const description = descInput.value.trim();
      const body = bodyTa.value.trim();
      const triggers = triggersInput.value
        .split(",")
        .map((t) => t.trim())
        .filter(Boolean);
      if (!name || !description || !body) {
        showToast("Name, description, and instructions are all required", "error");
        return;
      }
      try {
        const res = await brainSkillsRequest("PUT", { name, description, triggers, body });
        const savedName = res.skill?.name || name;
        brainSkillEditor = null;
        showToast(`Saved .spinui/skills/${savedName}/SKILL.md`, "success");
        await refreshBrain();
        renderBrain();
      } catch (err) {
        showToast(err.message || "Could not save project skill", "error");
      }
    });
    formActions.append(cancelBtn, saveBtn);
    form.appendChild(formActions);
    card.appendChild(form);
    setTimeout(() => (brainSkillEditor?.mode === "edit" ? bodyTa : nameInput).focus(), 0);
    return card;
  }

  // Inline install bar for project-local skills
  const installRow = document.createElement("div");
  installRow.className = "brain-skill-install";
  const installInput = document.createElement("input");
  installInput.type = "text";
  installInput.className = "brain-skill-input";
  installInput.placeholder = "Install into .spinui/skills/ from a local folder or git URL…";
  const installBtn = document.createElement("button");
  installBtn.type = "button";
  installBtn.className = "memory-add-btn";
  installBtn.innerHTML = `<span class="codicon codicon-cloud-download" aria-hidden="true"></span>Install`;
  const runInstall = async () => {
    const source = installInput.value.trim();
    if (!source) {
      installInput.focus();
      return;
    }
    installBtn.disabled = true;
    try {
      const res = await brainSkillsRequest("POST", { source });
      const count = Array.isArray(res.installed) ? res.installed.length : 1;
      installInput.value = "";
      showToast(`Installed ${count} project ${count === 1 ? "skill" : "skills"} into .spinui/skills/`, "success");
      await refreshBrain();
      renderBrain();
    } catch (err) {
      showToast(err.message || "Could not install skill", "error");
    } finally {
      installBtn.disabled = false;
    }
  };
  installBtn.addEventListener("click", () => void runInstall());
  installInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") {
      event.preventDefault();
      void runInstall();
    }
  });
  installRow.append(installInput, installBtn);
  card.appendChild(installRow);

  // Project skills list
  if (projectSkills.length === 0) {
    const empty = document.createElement("div");
    empty.className = "memory-empty";
    empty.textContent = "No project skills in .spinui/skills/ yet. Click “New project skill” to write a reusable playbook for this project, paste a git URL/folder above, or ask the agent to save one with project_brain.";
    card.appendChild(empty);
  } else {
    const list = document.createElement("div");
    list.className = "brain-skill-list";
    for (const sk of projectSkills) {
      list.appendChild(renderBrainSkillRow(sk, true));
    }
    card.appendChild(list);
  }

  // Optional skill preview box
  if (brainSkillPreview) {
    const preview = document.createElement("div");
    preview.className = "brain-skill-preview";
    const pBar = document.createElement("div");
    pBar.className = "brain-skill-preview-bar";
    const pTitle = document.createElement("span");
    pTitle.innerHTML = `<code>${escapeHTML(brainSkillPreview.name)}</code> <span class="brain-doc-desc">${brainSkillPreview.scope === "project" ? "Project skill" : "Global skill"}</span>`;
    const pClose = document.createElement("button");
    pClose.type = "button";
    pClose.className = "panel-icon-btn";
    pClose.title = "Close preview";
    pClose.innerHTML = `<span class="codicon codicon-close" aria-hidden="true"></span>`;
    pClose.addEventListener("click", () => {
      brainSkillPreview = null;
      renderBrain();
    });
    pBar.append(pTitle, pClose);
    preview.appendChild(pBar);

    const pBody = document.createElement("div");
    pBody.className = "brain-doc-body markdown-body";
    pBody.innerHTML = typeof renderMarkdown === "function"
      ? renderMarkdown(brainSkillPreview.body || "")
      : `<pre>${escapeHTML(brainSkillPreview.body || "")}</pre>`;
    preview.appendChild(pBody);
    card.appendChild(preview);
  }

  // Global skills reference section (read-only preview)
  if (globalSkills.length > 0) {
    const gSection = document.createElement("div");
    gSection.className = "brain-skill-global-section";
    const gTitle = document.createElement("div");
    gTitle.className = "brain-summary";
    gTitle.textContent = `Global skills also active in this project (${globalSkills.length} — manage in Settings → Skills):`;
    gSection.appendChild(gTitle);
    const gList = document.createElement("div");
    gList.className = "brain-skill-list";
    for (const sk of globalSkills) {
      gList.appendChild(renderBrainSkillRow(sk, false));
    }
    gSection.appendChild(gList);
    card.appendChild(gSection);
  }

  return card;
}

function renderBrainSkillRow(sk, isProject) {
  const row = document.createElement("div");
  row.className = "brain-skill-row" + (isProject ? " is-project" : "");

  const main = document.createElement("div");
  main.className = "brain-skill-row-main";
  const top = document.createElement("div");
  top.className = "brain-skill-row-top";
  const nameEl = document.createElement("code");
  nameEl.className = "brain-skill-row-name";
  nameEl.textContent = sk.name;
  top.appendChild(nameEl);

  const badge = document.createElement("span");
  badge.className = "brain-skill-scope-badge" + (isProject ? " is-project" : "");
  badge.textContent = isProject ? "project" : "global";
  top.appendChild(badge);

  if (Array.isArray(sk.files) && sk.files.length > 0) {
    const filesBadge = document.createElement("span");
    filesBadge.className = "brain-skill-scope-badge";
    filesBadge.textContent = `${sk.files.length} bundled ${sk.files.length === 1 ? "file" : "files"}`;
    filesBadge.title = sk.files.join(", ");
    top.appendChild(filesBadge);
  }
  main.appendChild(top);

  const desc = document.createElement("div");
  desc.className = "brain-skill-row-desc";
  desc.textContent = sk.description || "";
  main.appendChild(desc);

  if (Array.isArray(sk.triggers) && sk.triggers.length > 0) {
    const trig = document.createElement("div");
    trig.className = "brain-skill-row-triggers";
    trig.textContent = `Triggers: ${sk.triggers.join(", ")}`;
    main.appendChild(trig);
  }
  row.appendChild(main);

  const rowActions = document.createElement("div");
  rowActions.className = "brain-doc-actions";

  const viewBtn = document.createElement("button");
  viewBtn.type = "button";
  viewBtn.className = "panel-icon-btn";
  viewBtn.title = `Preview ${sk.name}`;
  viewBtn.innerHTML = `<span class="codicon codicon-eye" aria-hidden="true"></span>`;
  viewBtn.addEventListener("click", () => void openBrainSkillPreview(sk.name));
  rowActions.appendChild(viewBtn);

  if (isProject) {
    const editBtn = document.createElement("button");
    editBtn.type = "button";
    editBtn.className = "panel-icon-btn";
    editBtn.title = `Edit ${sk.name}`;
    editBtn.innerHTML = `<span class="codicon codicon-edit" aria-hidden="true"></span>`;
    editBtn.addEventListener("click", () => void openBrainSkillEditor(sk.name));
    rowActions.appendChild(editBtn);

    const delBtn = document.createElement("button");
    delBtn.type = "button";
    delBtn.className = "panel-icon-btn";
    delBtn.title = `Delete .spinui/skills/${sk.name}`;
    delBtn.innerHTML = `<span class="codicon codicon-trash" aria-hidden="true"></span>`;
    delBtn.addEventListener("click", async () => {
      const ok = await showConfirmDialog({
        title: `Delete project skill "${sk.name}"?`,
        lines: [`.spinui/skills/${sk.name}/ will be removed from this project.`],
        confirmLabel: "Delete",
      });
      if (!ok) return;
      try {
        await brainSkillsRequest("DELETE", { name: sk.name });
        if (brainSkillPreview?.name === sk.name) brainSkillPreview = null;
        showToast(`Deleted .spinui/skills/${sk.name}`, "success");
        await refreshBrain();
        renderBrain();
      } catch (err) {
        showToast(err.message || "Could not delete project skill", "error");
      }
    });
    rowActions.appendChild(delBtn);
  }
  row.appendChild(rowActions);
  return row;
}
