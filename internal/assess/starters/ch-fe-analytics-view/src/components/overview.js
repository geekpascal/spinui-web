export function renderOverview(root) {
  root.innerHTML = `
    <div class="stat-grid">
      <div class="stat-card">
        <p class="stat-label">Visits (30d)</p>
        <p class="stat-value">18,995</p>
        <p class="stat-delta up">+12.4%</p>
      </div>
      <div class="stat-card">
        <p class="stat-label">Signups (30d)</p>
        <p class="stat-value">1,284</p>
        <p class="stat-delta up">+8.1%</p>
      </div>
      <div class="stat-card">
        <p class="stat-label">Conversion</p>
        <p class="stat-value">4.5%</p>
        <p class="stat-delta down">-0.3%</p>
      </div>
      <div class="stat-card">
        <p class="stat-label">Churn</p>
        <p class="stat-value">1.9%</p>
        <p class="stat-delta up">-0.2%</p>
      </div>
    </div>
    <div class="panel">
      <h2>Traffic</h2>
      <p class="panel-empty">Open Analytics for the daily visits chart.</p>
    </div>
  `;
}
