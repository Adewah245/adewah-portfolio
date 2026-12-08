"use strict";

const apiBaseUrl = document.querySelector('meta[name="api-base-url"]')?.content.trim()
  || window.location.origin;
const loginPanel = document.querySelector("#login-panel");
const dashboard = document.querySelector("#dashboard");
const loginForm = document.querySelector("#login-form");
const loginStatus = document.querySelector("#login-status");
const dashboardStatus = document.querySelector("#dashboard-status");
const logoutButton = document.querySelector("#admin-logout");
const visitorRange = document.querySelector("#visitor-range");
const projectForm = document.querySelector("#project-form");
const projectFormStatus = document.querySelector("#project-form-status");
const credentialOutput = document.querySelector("#credential-output");
let csrfToken = "";
let projectReports = [];
let currentOverview = null;

function apiUrl(path) {
  return new URL(path, apiBaseUrl).toString();
}

function showSignedOut() {
  csrfToken = "";
  loginPanel.hidden = false;
  dashboard.hidden = true;
  logoutButton.hidden = true;
}

async function apiRequest(path, options = {}) {
  const headers = new Headers(options.headers || {});
  headers.set("Accept", "application/json");
  if (options.body && !headers.has("Content-Type")) {
    headers.set("Content-Type", "application/json");
  }
  if (options.method && options.method !== "GET" && csrfToken) {
    headers.set("X-CSRF-Token", csrfToken);
  }
  const response = await fetch(apiUrl(path), {
    ...options,
    headers,
    credentials: "include",
  });
  if (response.status === 401 && path !== "/api/admin/session") {
    showSignedOut();
  }
  let data = null;
  if (response.status !== 204) {
    try {
      data = await response.json();
    } catch {
      data = null;
    }
  }
  if (!response.ok) {
    throw new Error(data?.error?.message || `Request failed (HTTP ${response.status}).`);
  }
  return data;
}

function metricCard(label, value, note = "") {
  const card = document.createElement("article");
  card.className = "metric";
  const strong = document.createElement("strong");
  strong.textContent = typeof value === "number" ? value.toLocaleString() : value;
  const labelNode = document.createElement("span");
  labelNode.textContent = label;
  card.append(strong, labelNode);
  if (note) {
    const noteNode = document.createElement("small");
    noteNode.textContent = note;
    card.append(noteNode);
  }
  return card;
}

function renderOverview(report) {
  currentOverview = report;
  const metrics = document.querySelector("#overview-metrics");
  const projectDataKnown = report.integratedProjects > 0;
  metrics.replaceChildren(
    metricCard("Consented portfolio visitors", report.portfolioVisitors),
    metricCard("Portfolio page views", report.portfolioPageViews),
    metricCard("Reported project visitors", projectDataKnown ? report.projectVisitors : "Data unavailable"),
    metricCard("Project-card views", report.projectCardViews),
    metricCard("Outbound project clicks", report.outboundClicks),
    metricCard("Actual application visits", projectDataKnown ? report.applicationVisits : "Data unavailable"),
    metricCard("Reported project accounts", projectDataKnown ? report.projectAccounts : "Data unavailable"),
    metricCard("Active project accounts (30d)", projectDataKnown ? report.activeProjectAccounts : "Data unavailable"),
    metricCard("Integrated projects", report.integratedProjects, `of ${report.totalProjects} listed`),
  );
  const identityNote = report.uniquePeople === null
    ? "Combined unique people: Data unavailable. No consented cross-project identity matches have been reported."
    : `Verified combined unique people: ${report.uniquePeople.toLocaleString()}. Identity matching covers ${Math.round(report.identityMatchingCoverage * 100)}% of reported project accounts.`;
  document.querySelector("#identity-note").textContent = identityNote;
  document.querySelector("#coverage-note").textContent = projectDataKnown
    ? "Application and account totals include integrated projects only; portfolio events are consent-based."
    : "No project backend has reported yet; application visits, registrations, and active users are unavailable, not zero.";
}

function unavailableMetric(value, status) {
  if (value !== null && value !== undefined) {
    return Number(value).toLocaleString();
  }
  if (status === "not_connected" || status === "disabled") {
    return "Not connected";
  }
  return "Data unavailable";
}

function integrationBadge(status) {
  const badge = document.createElement("span");
  badge.className = `integration-status${status === "active" ? " is-active" : ""}`;
  const labels = {
    not_connected: "Not connected",
    configured: "Waiting for first report",
    active: "Active",
    disabled: "Disabled",
  };
  badge.textContent = labels[status] || "Data unavailable";
  return badge;
}

function renderProjectAnalytics(reports) {
  projectReports = reports;
  const comparisonRows = document.querySelector("#project-analytics-rows");
  const managementRows = document.querySelector("#project-management-rows");
  comparisonRows.replaceChildren();
  managementRows.replaceChildren();

  for (const report of reports) {
    const project = report.project;
    const comparisonRow = document.createElement("tr");
    comparisonRow.append(
      cell(project.title),
      cell(unavailableMetric(report.uniqueApplicationVisitors, project.integrationStatus)),
      cell(report.portfolioCardViews.toLocaleString()),
      cell(unavailableMetric(report.registeredAccounts, project.integrationStatus)),
      cell(unavailableMetric(report.mau, project.integrationStatus)),
      cell(project.deploymentStatus === "deployed" ? "Deployed" : "Not deployed"),
    );
    const integrationCell = document.createElement("td");
    integrationCell.append(integrationBadge(project.integrationStatus));
    comparisonRow.append(integrationCell);
    comparisonRows.append(comparisonRow);

    const managementRow = document.createElement("tr");
    managementRow.append(cell(project.title));
    const trackingCell = document.createElement("td");
    trackingCell.textContent = project.trackingEnabled ? "Enabled" : "Disabled";
    managementRow.append(trackingCell);

    const deploymentCell = document.createElement("td");
    const deploymentSelect = document.createElement("select");
    deploymentSelect.setAttribute("aria-label", `${project.title} deployment status`);
    for (const [value, label] of [["deployed", "Deployed"], ["not_deployed", "Not deployed"]]) {
      const option = document.createElement("option");
      option.value = value;
      option.textContent = label;
      option.selected = project.deploymentStatus === value;
      deploymentSelect.append(option);
    }
    deploymentSelect.addEventListener("change", () => updateProjectStatus(project.id, deploymentSelect.value));
    deploymentCell.append(deploymentSelect);
    managementRow.append(deploymentCell);

    const managementIntegrationCell = document.createElement("td");
    managementIntegrationCell.append(integrationBadge(project.integrationStatus));
    managementRow.append(managementIntegrationCell);

    const actions = document.createElement("td");
    const actionGroup = document.createElement("div");
    actionGroup.className = "table-actions";
    actionGroup.append(
      actionButton("Edit", () => beginProjectEdit(project)),
      actionButton(project.trackingEnabled ? "Disable tracking" : "Enable tracking", () => {
        updateProjectTracking(project.id, !project.trackingEnabled);
      }),
      actionButton("Rotate key", () => rotateProjectCredential(project.id)),
    );
    actions.append(actionGroup);
    managementRow.append(actions);
    managementRows.append(managementRow);
  }
}

function cell(value) {
  const item = document.createElement("td");
  item.textContent = String(value);
  return item;
}

function actionButton(label, action) {
  const button = document.createElement("button");
  button.className = "button button-secondary";
  button.type = "button";
  button.textContent = label;
  button.addEventListener("click", action);
  return button;
}

function renderBreakdown(listId, items) {
  const list = document.querySelector(listId);
  list.replaceChildren();
  if (!items.length) {
    const item = document.createElement("li");
    item.textContent = "No data recorded";
    list.append(item);
    return;
  }
  for (const entry of items) {
    const item = document.createElement("li");
    const name = document.createElement("span");
    name.textContent = entry.name || "Direct / unknown";
    const count = document.createElement("strong");
    count.textContent = entry.count.toLocaleString();
    item.append(name, count);
    list.append(item);
  }
}

function renderVisitorAnalytics(report) {
  const summaries = document.querySelector("#traffic-summaries");
  summaries.replaceChildren(
    metricCard("Page views · 7 days", report.last7Days.portfolioPageViews),
    metricCard("Unique visitors · 7 days", report.last7Days.uniqueVisitors),
    metricCard("Page views · 30 days", report.last30Days.portfolioPageViews),
    metricCard("Unique visitors · 30 days", report.last30Days.uniqueVisitors),
    metricCard("Project card views · 30 days", report.last30Days.projectCardViews),
    metricCard("Outbound clicks · 30 days", report.last30Days.outboundClicks),
    metricCard("Application visits · 30 days", report.last30Days.applicationVisits),
  );
  const rows = document.querySelector("#visitor-daily-rows");
  rows.replaceChildren();
  for (const entry of report.daily) {
    const row = document.createElement("tr");
    row.append(
      cell(entry.day),
      cell(entry.portfolioPageViews.toLocaleString()),
      cell(entry.portfolioUniqueVisitors.toLocaleString()),
      cell(entry.newVisitors.toLocaleString()),
      cell(entry.returningVisitors.toLocaleString()),
    );
    rows.append(row);
  }
  renderBreakdown("#referral-list", report.referrals);
  renderBreakdown("#device-list", report.devices);
  renderBreakdown("#browser-list", report.browsers);
  document.querySelector("#country-status").textContent = report.countryStatus === "available"
    ? "Available"
    : "Data unavailable: no trusted country signal is configured.";
}

function renderUserAnalytics(report) {
  const metrics = document.querySelector("#user-metrics");
  metrics.replaceChildren(
    metricCard("Daily active users (DAU)", report.dau),
    metricCard("Weekly active users (WAU)", report.wau),
    metricCard("Monthly active users (MAU)", report.mau),
    metricCard("Reported project accounts", currentOverview.integratedProjects > 0 ? report.projectAccounts : "Data unavailable"),
    metricCard("Verified unique people", report.uniquePeople === null ? "Data unavailable" : report.uniquePeople),
  );
  document.querySelector("#user-identity-note").textContent =
    `Identity matching coverage: ${Math.round(report.identityMatchingCoverage * 100)}% of reported project accounts. Values are per-project accounts unless verified cross-project identity matching is available.`;
  const rows = document.querySelector("#user-daily-rows");
  rows.replaceChildren();
  for (const entry of report.daily) {
    const row = document.createElement("tr");
    row.append(
      cell(entry.day),
      cell(entry.registrations.toLocaleString()),
      cell(entry.activeUsers.toLocaleString()),
    );
    rows.append(row);
  }
}

async function loadDashboard() {
  dashboardStatus.textContent = "Loading analytics…";
  try {
    const days = visitorRange.value;
    const [overview, visitors, projects, users] = await Promise.all([
      apiRequest("/api/admin/analytics/overview"),
      apiRequest(`/api/admin/analytics/visitors?days=${encodeURIComponent(days)}`),
      apiRequest("/api/admin/analytics/projects"),
      apiRequest(`/api/admin/analytics/users?days=${encodeURIComponent(days)}`),
    ]);
    renderOverview(overview);
    renderVisitorAnalytics(visitors);
    renderProjectAnalytics(projects);
    renderUserAnalytics(users);
    dashboardStatus.textContent = "Analytics refreshed.";
  } catch (error) {
    dashboardStatus.textContent = error.message;
  }
}

async function checkSession() {
  try {
    const session = await apiRequest("/api/admin/session");
    csrfToken = session.csrf;
    document.querySelector("#dashboard-account").textContent = `Signed in as ${session.email}`;
    loginPanel.hidden = true;
    dashboard.hidden = false;
    logoutButton.hidden = false;
    await loadDashboard();
  } catch {
    showSignedOut();
  }
}

loginForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const formData = new FormData(loginForm);
  loginStatus.textContent = "Signing in…";
  const submitButton = loginForm.querySelector("button[type=submit]");
  submitButton.disabled = true;
  try {
    const session = await apiRequest("/api/admin/session", {
      method: "POST",
      body: JSON.stringify({
        email: String(formData.get("email") || ""),
        password: String(formData.get("password") || ""),
      }),
    });
    csrfToken = session.csrf;
    loginForm.reset();
    await checkSession();
  } catch (error) {
    loginStatus.textContent = error.message;
  } finally {
    submitButton.disabled = false;
  }
});

logoutButton.addEventListener("click", async () => {
  try {
    await apiRequest("/api/admin/session", { method: "DELETE" });
    showSignedOut();
    loginStatus.textContent = "You are signed out.";
  } catch (error) {
    dashboardStatus.textContent = error.message;
  }
});

document.querySelector("#refresh-dashboard").addEventListener("click", loadDashboard);
visitorRange.addEventListener("change", loadDashboard);

async function updateProjectStatus(projectId, deploymentStatus) {
  dashboardStatus.textContent = "Updating deployment status…";
  try {
    await apiRequest(`/api/admin/projects/${encodeURIComponent(projectId)}/status`, {
      method: "PATCH",
      body: JSON.stringify({ deploymentStatus }),
    });
    await loadDashboard();
  } catch (error) {
    dashboardStatus.textContent = error.message;
  }
}

async function updateProjectTracking(projectId, enabled) {
  if (enabled && !window.confirm("Enable project-level tracking and backend event reporting for this project?")) {
    return;
  }
  dashboardStatus.textContent = "Updating tracking state…";
  try {
    await apiRequest(`/api/admin/projects/${encodeURIComponent(projectId)}/tracking`, {
      method: "PATCH",
      body: JSON.stringify({ enabled }),
    });
    await loadDashboard();
  } catch (error) {
    dashboardStatus.textContent = error.message;
  }
}

async function rotateProjectCredential(projectId) {
  if (!window.confirm("Rotate this project's reporting credential? The old credential will stop working immediately.")) {
    return;
  }
  dashboardStatus.textContent = "Rotating project credential…";
  credentialOutput.hidden = true;
  try {
    const result = await apiRequest(`/api/admin/projects/${encodeURIComponent(projectId)}/credentials/rotate`, {
      method: "POST",
      body: "{}",
    });
    document.querySelector("#new-credential").value = result.credential;
    credentialOutput.hidden = false;
    document.querySelector("#credential-status").textContent = "Credential created. Copy and store it securely; it will not be shown again.";
    await loadDashboard();
  } catch (error) {
    dashboardStatus.textContent = error.message;
  }
}

function beginProjectEdit(project) {
  projectForm.dataset.editingId = project.id;
  projectForm.querySelector("h3").textContent = `Edit project: ${project.title}`;
  projectForm.querySelector("button[type=submit]").textContent = "Save changes";
  for (const field of ["id", "title", "description", "category", "deploymentStatus", "liveDemoUrl", "githubUrl"]) {
    const input = projectForm.elements.namedItem(field);
    if (input) {
      input.value = project[field] || "";
    }
  }
  projectForm.elements.namedItem("id").disabled = true;
  projectForm.elements.namedItem("technologies").value = project.technologies.join(", ");
  projectForm.scrollIntoView({ behavior: "smooth", block: "center" });
  projectForm.elements.namedItem("title").focus();
}

function resetProjectForm() {
  projectForm.reset();
  delete projectForm.dataset.editingId;
  projectForm.querySelector("h3").textContent = "Add project";
  projectForm.querySelector("button[type=submit]").textContent = "Add project";
  projectForm.elements.namedItem("id").disabled = false;
}

projectForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  const form = new FormData(projectForm);
  const project = {
    id: String(form.get("id") || ""),
    title: String(form.get("title") || "").trim(),
    description: String(form.get("description") || "").trim(),
    category: String(form.get("category") || "").trim(),
    technologies: String(form.get("technologies") || "").split(",").map((value) => value.trim()).filter(Boolean),
    deploymentStatus: String(form.get("deploymentStatus") || ""),
    liveDemoUrl: String(form.get("liveDemoUrl") || "").trim(),
    githubUrl: String(form.get("githubUrl") || "").trim(),
  };
  const editingId = projectForm.dataset.editingId;
  projectFormStatus.textContent = editingId ? "Saving project changes…" : "Adding project…";
  try {
    await apiRequest(
      editingId ? `/api/admin/projects/${encodeURIComponent(editingId)}` : "/api/admin/projects",
      {
        method: editingId ? "PUT" : "POST",
        body: JSON.stringify(project),
      },
    );
    resetProjectForm();
    projectFormStatus.textContent = "Project saved.";
    await loadDashboard();
  } catch (error) {
    projectFormStatus.textContent = error.message;
  }
});

document.querySelector("#copy-credential").addEventListener("click", async () => {
  const credential = document.querySelector("#new-credential");
  try {
    await navigator.clipboard.writeText(credential.value);
    document.querySelector("#credential-status").textContent = "Credential copied. Store it in the project's backend secret manager.";
  } catch {
    credential.focus();
    credential.select();
    document.querySelector("#credential-status").textContent = "Copy is unavailable; select and copy the credential manually.";
  }
});

checkSession();
