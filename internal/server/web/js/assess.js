/**
 * HyperHat Assessment — full-app mode.
 * Launch via ?hh_token= from the HyperHat dashboard (no in-Studio picker/report).
 */

const Assessment = {
  run: null,
  timerInterval: null,
  pendingEvents: [],
  submitConfirmResolver: null,
  hyperhatAssessmentId: null,
  returnUrl: null,
  _initPromise: null,

  async init() {
    // Single-flight: app.js and any other caller share one boot.
    if (this._initPromise) return this._initPromise;
    this._initPromise = this._doInit();
    return this._initPromise;
  },

  async _doInit() {
    this.bindUI();
    this.bindVisibility();
    this.showLaunchingState();

    const params = new URLSearchParams(window.location.search);
    const hhToken = params.get("hh_token");
    const challengeId = params.get("assessment");

    if (hhToken) {
      await this.launchFromToken(hhToken);
      return Boolean(this.run);
    }

    this.restoreHyperhatLaunch();

    // Prefer resuming an active run (refresh must not reset the timer).
    if (await this.tryResumeActiveRun(challengeId)) {
      return true;
    }

    if (challengeId) {
      await this.startChallenge(challengeId);
      return Boolean(this.run);
    }

    this.showDashboardPrompt();
    return false;
  },

  showLaunchingState() {
    const gate = document.getElementById("assessmentGate");
    if (!gate) return;
    gate.hidden = false;
    gate.innerHTML = `<p class="assessment-gate-loading">Starting your assessment…</p>`;
  },

  async tryResumeActiveRun(expectedChallengeId = null) {
    if (typeof currentSessionId === "undefined" || !currentSessionId) {
      return false;
    }
    try {
      const res = await fetch(`/api/assessment/run?session=${encodeURIComponent(currentSessionId)}`);
      if (!res.ok) return false;
      const data = await res.json();
      const run = data.run;
      if (!run || run.status !== "active") return false;
      if (expectedChallengeId && run.challengeId !== expectedChallengeId) return false;

      this.run = {
        runId: run.id,
        sessionId: run.sessionId,
        agentId: run.agentId,
        project: run.project,
        challengeId: run.challengeId,
        title: data.title,
        brief: data.brief,
        role: data.role,
        difficulty: data.difficulty,
        timeLimitMinutes: run.timeLimitMinutes ?? data.timeLimitMinutes,
        startedAt: run.startedAt,
        hyperhatAssessmentId: this.hyperhatAssessmentId,
        returnUrl: this.returnUrl,
        resumed: true,
      };
      this.persistRunClock(this.run);
      this.hideGate();
      this.enterAssessmentMode(this.run);

      if (run.agentId && typeof persistActiveAgentId === "function") {
        persistActiveAgentId(run.agentId);
      } else if (run.agentId && typeof currentAgentId !== "undefined") {
        currentAgentId = run.agentId;
      }
      if (typeof openApp === "function") {
        await openApp(this.run.sessionId, this.run.project);
      } else if (typeof ensureProjectsLoaded === "function") {
        await ensureProjectsLoaded();
      }

      window.history.replaceState({}, "", `/?assessment=${encodeURIComponent(this.run.challengeId)}`);
      return true;
    } catch {
      return false;
    }
  },

  persistRunClock(run) {
    try {
      if (!run?.runId || !run?.startedAt) return;
      sessionStorage.setItem(
        "hh.assessmentClock",
        JSON.stringify({
          runId: run.runId,
          challengeId: run.challengeId,
          startedAt: run.startedAt,
          timeLimitMinutes: run.timeLimitMinutes,
        })
      );
    } catch {
      /* ignore */
    }
  },

  restoreRunClock(runId, challengeId) {
    try {
      const raw = sessionStorage.getItem("hh.assessmentClock");
      if (!raw) return null;
      const saved = JSON.parse(raw);
      if (!saved?.startedAt) return null;
      if (runId && saved.runId && saved.runId !== runId) return null;
      if (challengeId && saved.challengeId && saved.challengeId !== challengeId) return null;
      return saved;
    } catch {
      return null;
    }
  },

  bindUI() {
    document.getElementById("assessmentBriefToggle")?.addEventListener("click", () => this.toggleBrief());
    document.getElementById("assessmentSubmitBtn")?.addEventListener("click", () => this.confirmSubmit());
    this.initSubmitDialog();
  },

  initSubmitDialog() {
    const dialog = document.getElementById("assessmentSubmitDialog");
    dialog?.addEventListener("close", () => {
      if (!this.submitConfirmResolver) return;
      this.submitConfirmResolver(dialog.returnValue === "confirm");
      this.submitConfirmResolver = null;
    });
  },

  confirmSubmitAssessment() {
    return new Promise((resolve) => {
      const dialog = document.getElementById("assessmentSubmitDialog");
      if (!dialog) {
        resolve(window.confirm("Submit your assessment? You won't be able to make more changes after this."));
        return;
      }
      this.submitConfirmResolver = resolve;
      dialog.showModal();
    });
  },

  toggleBrief(forceState) {
    const current = window.StudioEditor?.getView?.() ?? "editor";
    const wantBrief = forceState !== undefined ? forceState : current !== "brief";
    window.StudioEditor?.setView?.(wantBrief ? "brief" : "editor");
    this.logEvent("view_changed", {
      from: current,
      to: wantBrief ? "brief" : "editor",
      source: "assessment_header",
    });
    const briefBtn = document.getElementById("assessmentBriefToggle");
    briefBtn?.classList.toggle("active", wantBrief);
    if (wantBrief) {
      briefBtn?.classList.add("brief-read");
    }
  },

  briefBodyMarkdown(brief) {
    return String(brief || "")
      .trim()
      .replace(/^##\s+[^\n]+\n?/, "");
  },

  renderBriefMetaText(run) {
    const role = this.formatRole(run.role);
    const difficulty = this.formatDifficulty(run.difficulty);
    const mins = run.timeLimitMinutes ? `${run.timeLimitMinutes} min` : "";
    return [role, difficulty, mins].filter(Boolean).join(" · ");
  },

  renderBrief(run) {
    const titleEl = document.getElementById("assessmentBriefTitle");
    const metaEl = document.getElementById("assessmentBriefMeta");
    const bodyEl = document.getElementById("assessmentBriefBody");
    if (!bodyEl || !run?.brief) return;

    if (titleEl) titleEl.textContent = run.title || run.challengeId || "Assessment";
    if (metaEl) metaEl.textContent = this.renderBriefMetaText(run);

    const markdown = this.briefBodyMarkdown(run.brief);
    bodyEl.innerHTML =
      typeof marked !== "undefined" ? marked.parse(markdown) : `<pre>${escapeHtml(markdown)}</pre>`;
  },

  showBriefView() {
    window.StudioEditor?.showBriefTab?.();
    window.StudioEditor?.setView?.("brief");
    const briefBtn = document.getElementById("assessmentBriefToggle");
    briefBtn?.classList.add("active", "brief-read");
  },

  bindVisibility() {
    document.addEventListener("visibilitychange", () => {
      if (!this.run || document.visibilityState === "visible") return;
      this.logEvent("tab_switch", { hidden: true });
    });
  },


  persistHyperhatLaunch() {
    try {
      if (this.hyperhatAssessmentId) {
        sessionStorage.setItem("hh.assessmentId", this.hyperhatAssessmentId);
      }
      if (this.returnUrl) {
        sessionStorage.setItem("hh.returnUrl", this.returnUrl);
      }
    } catch {
      /* ignore */
    }
  },

  restoreHyperhatLaunch() {
    try {
      if (!this.hyperhatAssessmentId) {
        this.hyperhatAssessmentId = sessionStorage.getItem("hh.assessmentId") || null;
      }
      if (!this.returnUrl) {
        this.returnUrl = sessionStorage.getItem("hh.returnUrl") || null;
      }
    } catch {
      /* ignore */
    }
  },
  clearLaunchTokenFromUrl() {
    const url = new URL(window.location.href);
    url.searchParams.delete("hh_token");
    const qs = url.searchParams.toString();
    window.history.replaceState({}, "", qs ? `${url.pathname}?${qs}` : url.pathname);
  },

  async launchFromToken(token) {
    try {
      const res = await fetch("/api/assessment/launch", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          token,
          studioSessionId: typeof currentSessionId !== "undefined" ? currentSessionId : undefined,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || "Launch failed");

      this.clearLaunchTokenFromUrl();
      this.hyperhatAssessmentId = data.assessmentId || null;
      this.returnUrl = data.returnUrl || null;
      this.persistHyperhatLaunch();

      if (!data.challengeId) {
        throw new Error("Missing challengeId from launch exchange");
      }

      await this.startChallenge(data.challengeId, {
        hyperhatAssessmentId: data.assessmentId,
        returnUrl: data.returnUrl,
        title: data.title,
      });
    } catch (err) {
      this.clearLaunchTokenFromUrl();
      alert(`Could not launch assessment: ${err.message}`);
      this.showDashboardPrompt();
    }
  },

  showDashboardPrompt() {
    document.body.classList.remove("assessment-active");
    const gate = document.getElementById("assessmentGate");
    if (gate) {
      gate.hidden = false;
      gate.innerHTML = `<p>Start an assessment from your HyperHat dashboard.</p>`;
      return;
    }
    alert("Start an assessment from your HyperHat dashboard.");
  },

  hideGate() {
    const gate = document.getElementById("assessmentGate");
    if (gate) gate.hidden = true;
  },

  async startChallenge(challengeId, opts = {}) {
    try {
      // Assessment attempts must be isolated from prior attempts. Using the
      // existing Studio sessionId can cause `/api/assessment/start` to resume an
      // older active run for this session+challenge, leaking old chat/UI state.
      const freshSessionId = crypto.randomUUID();
      const agentId = crypto.randomUUID();
      const res = await fetch("/api/assessment/start", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          challengeId,
          sessionId: typeof freshSessionId !== "undefined" ? freshSessionId : undefined,
          agentId,
        }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Failed to start assessment");

      if (typeof switchToSession === "function" && data.sessionId !== currentSessionId) {
        await switchToSession(data.sessionId);
      }

      // Ensure app.js global state + localStorage are aligned for the session
      // before we persist agent IDs (persistActiveAgentId uses currentSessionId).
      if (typeof currentSessionId !== "undefined") currentSessionId = data.sessionId;
      localStorage.setItem("spinui.sessionId", data.sessionId);
      if (typeof persistActiveAgentId === "function") {
        persistActiveAgentId(data.agentId);
      } else if (typeof currentAgentId !== "undefined") {
        currentAgentId = data.agentId;
        localStorage.setItem(`spinui.agentId.${data.sessionId}`, data.agentId);
      }

      // Fresh attempt starts with one untitled agent tab. Challenge name lives in
      // the assessment header — the tab renames from the first real message.
      if (typeof agentThreads !== "undefined" && Array.isArray(agentThreads)) {
        agentThreads = [
          {
            id: data.agentId,
            title: typeof DEFAULT_SESSION_TITLE !== "undefined" ? DEFAULT_SESSION_TITLE : "Untitled agent",
            project: data.project || "",
            updatedAt: "",
          },
        ];
        if (typeof saveAgentOrder === "function") saveAgentOrder();
      }
      if (typeof renderSessionBar === "function") {
        renderSessionBar();
      }

      if (opts.hyperhatAssessmentId) {
        this.hyperhatAssessmentId = opts.hyperhatAssessmentId;
      }
      if (opts.returnUrl) {
        this.returnUrl = opts.returnUrl;
      }
      if (opts.title) {
        data.title = opts.title;
      }
      this.restoreHyperhatLaunch();
      this.persistHyperhatLaunch();

      data.hyperhatAssessmentId = this.hyperhatAssessmentId;
      data.returnUrl = this.returnUrl;

      this.run = data;
      this.persistRunClock(data);
      this.hideGate();
      this.enterAssessmentMode(data);

      if (typeof openApp === "function") {
        await openApp(data.sessionId, data.project);
      } else if (typeof ensureProjectsLoaded === "function") {
        await ensureProjectsLoaded();
      }

      window.history.replaceState({}, "", `/?assessment=${encodeURIComponent(challengeId)}`);
    } catch (err) {
      alert(`Could not start assessment: ${err.message}`);
      this.showDashboardPrompt();
    }
  },

  enterAssessmentMode(run) {
    document.body.classList.add("assessment-active");

    this.pinAssessmentAgent(run);
    // Ensure the chat UI is restored for the pinned assessment agent.
    // Without this, the messages panel can still show a previous agent's
    // history until the user switches tabs.
    if (typeof restoreChatFromAgent === "function" && run?.agentId) {
      void restoreChatFromAgent(run.agentId);
    }
    this.updateHeader(run);
    this.renderBrief(run);
    this.showBriefView();

    this.startTimer(run.timeLimitMinutes, run.startedAt);
    this.applyAssessmentChrome(run);
  },

  pinAssessmentAgent(run) {
    if (!run?.agentId) return;
    const untitled =
      typeof DEFAULT_SESSION_TITLE !== "undefined" ? DEFAULT_SESSION_TITLE : "Untitled agent";

    if (typeof persistActiveAgentId === "function") {
      persistActiveAgentId(run.agentId);
    } else if (typeof currentAgentId !== "undefined") {
      currentAgentId = run.agentId;
    }

    // Pin the primary assessment agent without removing other agent tabs —
    // candidates often open fresh agent chats for new context mid-attempt.
    // Keep any title already set from the first user message; otherwise untitled.
    if (typeof agentThreads !== "undefined" && Array.isArray(agentThreads)) {
      const existing = agentThreads.find((agent) => agent.id === run.agentId);
      const hasRealTitle =
        existing?.title &&
        typeof isPlaceholderSessionTitle === "function"
          ? !isPlaceholderSessionTitle(existing.title)
          : Boolean(existing?.title && existing.title !== untitled);
      const assessmentAgent = {
        id: run.agentId,
        title: hasRealTitle ? existing.title : untitled,
        project: run.project || existing?.project || "",
        updatedAt: existing?.updatedAt || "",
      };
      agentThreads = agentThreads.filter((agent) => agent.id !== run.agentId);
      agentThreads.unshift(assessmentAgent);
      if (typeof saveAgentOrder === "function") {
        saveAgentOrder();
      }
    }

    if (typeof renderSessionBar === "function") {
      renderSessionBar();
    }
  },

  updateHeader(run) {
    const label = document.getElementById("assessmentBarLabel");
    if (label) {
      label.textContent = run.title || run.challengeId;
      label.title = run.title || run.challengeId;
    }

    const meta = document.getElementById("assessmentBarMeta");
    if (meta) {
      const role = this.formatRole(run.role);
      const difficulty = this.formatDifficulty(run.difficulty);
      const mins = run.timeLimitMinutes ? `${run.timeLimitMinutes} min` : "";
      meta.textContent = [role, difficulty, mins].filter(Boolean).join(" · ");
    }
  },

  formatRole(role) {
    const map = {
      frontend: "Frontend",
      "rapid-prototyper": "Rapid Prototyper",
      backend: "Backend",
      fullstack: "Full Stack",
    };
    return map[role] || role || "";
  },

  formatDifficulty(difficulty) {
    const map = { entry: "Entry", mid: "Mid", senior: "Senior" };
    return map[difficulty] || difficulty || "";
  },

  applyAssessmentChrome(run) {
    const emptyTitle = document.getElementById("editorEmptyTitle");
    const emptyMessage = document.getElementById("editorEmptyMessage");
    if (emptyTitle) emptyTitle.textContent = "No file open";
    if (emptyMessage) {
      emptyMessage.textContent = "Open a file from the explorer, or switch to the Brief tab to review requirements.";
    }

    const taskInput = document.getElementById("taskInput");
    if (taskInput) {
      taskInput.placeholder = "Describe what you want to build or change…";
    }
  },

  startTimer(limitMinutes, startedAtISO) {
    clearInterval(this.timerInterval);
    const el = document.getElementById("assessmentTimerText");
    const parent = document.getElementById("assessmentTimer");
    if (!el || !parent) return;

    let startedAt = startedAtISO ? new Date(startedAtISO).getTime() : NaN;
    if (!Number.isFinite(startedAt)) {
      const saved = this.restoreRunClock(this.run?.runId, this.run?.challengeId);
      if (saved?.startedAt) {
        startedAt = new Date(saved.startedAt).getTime();
        if (saved.timeLimitMinutes && !limitMinutes) {
          limitMinutes = saved.timeLimitMinutes;
        }
      }
    }
    if (!Number.isFinite(startedAt)) {
      startedAt = Date.now();
    }

    // Keep a durable client copy so refresh always has the original start time.
    if (this.run) {
      this.run.startedAt = new Date(startedAt).toISOString();
      this.persistRunClock({
        ...this.run,
        startedAt: this.run.startedAt,
        timeLimitMinutes: limitMinutes,
      });
    }

    const limitMs = (limitMinutes || 30) * 60 * 1000;

    const tick = () => {
      const elapsed = Date.now() - startedAt;
      const remaining = Math.max(0, limitMs - elapsed);
      const mins = Math.floor(remaining / 60000);
      const secs = Math.floor((remaining % 60000) / 1000);
      el.textContent = `${String(mins).padStart(2, "0")}:${String(secs).padStart(2, "0")}`;

      const pct = remaining / limitMs;
      parent.classList.toggle("is-warning", pct <= 0.25 && pct > 0.1);
      parent.classList.toggle("is-critical", pct <= 0.1);

      if (remaining <= 0) {
        clearInterval(this.timerInterval);
        this.timerInterval = null;
        this.lockComposerForTimeout();
        void this.submit(true);
      }
    };

    tick();
    this.timerInterval = setInterval(tick, 1000);

    // Catch background-tab timer drift when the tab becomes visible again.
    if (!this._visibilityBound) {
      this._visibilityBound = true;
      document.addEventListener("visibilitychange", () => {
        if (document.visibilityState === "visible" && this.run?.runId && this.timerInterval) {
          tick();
        }
      });
    }
  },

  lockComposerForTimeout() {
    const taskInput = document.getElementById("taskInput");
    const sendBtn = document.getElementById("sendButton");
    if (taskInput) {
      taskInput.disabled = true;
      taskInput.placeholder = "Time’s up — submitting your assessment…";
    }
    if (sendBtn) sendBtn.disabled = true;
    document.body.classList.add("assessment-timed-out");
  },

  onPreviewOpened(source = "candidate") {
    if (!this.run) return;
    // Auto-refresh while the agent edits must not count as candidate verification.
    if (source === "auto") return;
    this.logEvent("preview_opened", {
      project: typeof currentProject !== "undefined" ? currentProject : "",
      source: source || "candidate",
    });
  },

  logEvent(eventType, payload = {}) {
    if (!this.run?.runId) return;
    this.pendingEvents.push({
      eventType,
      turn: 0,
      payload: { actor: "candidate", ...payload },
    });
    if (this.pendingEvents.length >= 5) {
      this.flushTelemetry();
    } else {
      clearTimeout(this._telemetryFlush);
      this._telemetryFlush = setTimeout(() => this.flushTelemetry(), 800);
    }
    if (!this._unloadFlushBound) {
      this._unloadFlushBound = true;
      window.addEventListener("pagehide", () => {
        void this.flushTelemetry();
      });
    }
  },

  async flushTelemetry() {
    if (!this.run?.runId || this.pendingEvents.length === 0) return;
    const events = this.pendingEvents.splice(0);
    try {
      const res = await fetch("/api/assessment/telemetry", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ runId: this.run.runId, events }),
      });
      if (res.status === 409) {
        const data = await res.json().catch(() => ({}));
        if (data.timedOut) {
          this.lockComposerForTimeout();
          void this.submit(true);
        }
      }
    } catch {
      this.pendingEvents.unshift(...events);
    }
  },

  async confirmSubmit() {
    if (!this.run) return;
    const ok = await this.confirmSubmitAssessment();
    if (!ok) return;
    await this.submit(false);
  },

  async notifyHyperhatComplete(score) {
    const assessmentId = this.run?.hyperhatAssessmentId || this.hyperhatAssessmentId;
    if (!assessmentId) return null;

    const res = await fetch("/api/assessment/notify-complete", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        assessmentId,
        studioRunId: this.run?.runId,
        studioSessionId: this.run?.sessionId || (typeof currentSessionId !== "undefined" ? currentSessionId : undefined),
        score,
      }),
    });
    const data = await res.json().catch(() => ({}));
    if (!res.ok) throw new Error(data.error || "Failed to notify HyperHat");
    return data;
  },

  async submit(auto, attempt = 0) {
    if (!this.run?.runId) return;
    if (this._submitting) return;
    this._submitting = true;
    clearInterval(this.timerInterval);
    this.timerInterval = null;
    if (auto) this.lockComposerForTimeout();
    await this.flushTelemetry();

    const submitBtn = document.getElementById("assessmentSubmitBtn");
    if (submitBtn) {
      submitBtn.disabled = true;
      submitBtn.textContent = auto ? "Time's up — scoring…" : "Scoring…";
    }

    try {
      const res = await fetch("/api/assessment/submit", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ runId: this.run.runId }),
      });
      const data = await res.json();
      if (!res.ok) throw new Error(data.error || "Submit failed");

      const score = data.score || data.run?.score;
      let returnUrl = this.run?.returnUrl || this.returnUrl || null;

      const assessmentId = this.run?.hyperhatAssessmentId || this.hyperhatAssessmentId;
      if (assessmentId) {
        if (submitBtn) submitBtn.textContent = "Saving…";
        try {
          const notify = await this.notifyHyperhatComplete(score);
          if (notify?.returnUrl) returnUrl = notify.returnUrl;
        } catch (notifyErr) {
          console.warn("HyperHat notify-complete failed:", notifyErr);
        }
      }

      if (returnUrl) {
        window.location.href = returnUrl;
        return;
      }

      document.body.classList.remove("assessment-active");
      if (typeof showToast === "function") {
        showToast("Submitted", "success");
      } else {
        alert("Submitted");
      }
      if (submitBtn) {
        submitBtn.disabled = true;
        submitBtn.textContent = "Submitted";
      }
    } catch (err) {
      this._submitting = false;
      // Auto-submit must not leave the session open past the limit.
      if (auto && attempt < 5) {
        if (submitBtn) submitBtn.textContent = "Retrying submit…";
        this.lockComposerForTimeout();
        setTimeout(() => void this.submit(true, attempt + 1), 2000 * (attempt + 1));
        return;
      }
      alert(`Submit failed: ${err.message}`);
      if (submitBtn) {
        submitBtn.disabled = false;
        submitBtn.textContent = "Submit";
      }
      if (auto) {
        // Keep composer locked; candidate must click Submit to finish.
        this.lockComposerForTimeout();
        if (submitBtn) {
          submitBtn.disabled = false;
          submitBtn.textContent = "Submit now";
        }
      }
    } finally {
      if (!auto || attempt >= 5) {
        // leave _submitting true after success redirect; clear only on terminal failure above
      }
    }
  },
};

function escapeHtml(str) {
  return String(str)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;");
}

window.Assessment = Assessment;
