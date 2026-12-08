"use strict";

const apiBaseUrl = document.querySelector('meta[name="api-base-url"]')?.content.trim()
  || window.location.origin;
const projectGrid = document.querySelector("#project-grid");
const projectStatus = document.querySelector("#project-status");
const emptyMessage = document.querySelector("#project-empty");
const filterButtons = document.querySelectorAll(".filter-button");
const contactForm = document.querySelector("#contact-form");
const contactFormStatus = document.querySelector("#contact-form-status");
const contactSubmit = document.querySelector("#contact-submit");
const consentPanel = document.querySelector("#analytics-consent");
const consentStatus = document.querySelector("#analytics-consent-status");
const consentButtons = document.querySelectorAll("#analytics-accept, #analytics-decline");
const privacySettings = document.querySelector("#privacy-settings");
let projects = [];
let selectedCategory = "All";
let analyticsConsented = false;
let projectCardObserver = null;
const trackedProjectCards = new Set();

function apiUrl(path) {
  return new URL(path, apiBaseUrl).toString();
}

function normalizeProject(project) {
  if (
    !project ||
    typeof project.id !== "string" ||
    typeof project.title !== "string" ||
    typeof project.description !== "string" ||
    typeof project.category !== "string" ||
    !Array.isArray(project.technologies)
  ) {
    throw new Error("The project API returned an invalid project.");
  }
  return project;
}

function createProjectCard(project) {
  const card = document.createElement("article");
  card.className = "project-card";
  card.dataset.projectId = project.id;

  const top = document.createElement("div");
  top.className = "project-card-top";

  const category = document.createElement("span");
  category.className = "project-category";
  category.textContent = project.category;
  top.append(category);

  const statusLabels = {
    deployed: "Deployed",
    not_deployed: "Not deployed",
  };
  if (statusLabels[project.deploymentStatus]) {
    const status = document.createElement("span");
    status.className = `project-status-badge is-${project.deploymentStatus}`;
    status.textContent = statusLabels[project.deploymentStatus];
    top.append(status);
  }
  card.append(top);

  const title = document.createElement("h3");
  title.className = "project-title";
  title.textContent = project.title;
  card.append(title);

  const description = document.createElement("p");
  description.className = "project-description";
  description.textContent = project.description;
  card.append(description);

  if (project.technologies.length > 0) {
    const technologyList = document.createElement("ul");
    technologyList.className = "tag-list project-tech";
    technologyList.setAttribute("aria-label", `${project.title} technologies`);

    for (const technology of project.technologies) {
      const tag = document.createElement("li");
      tag.textContent = technology;
      technologyList.append(tag);
    }

    card.append(technologyList);
  }

  const links = [
    ["GitHub", project.githubUrl],
    ["Live demo", project.liveDemoUrl],
  ].filter(([, url]) => typeof url === "string" && url.length > 0);

  if (links.length > 0) {
    const linkList = document.createElement("div");
    linkList.className = "project-links";

    for (const [label, rawUrl] of links) {
      let url;
      try {
        url = new URL(rawUrl);
      } catch {
        console.error(`Invalid ${label} URL for project "${project.title}".`);
        continue;
      }

      if (url.protocol !== "https:") {
        console.error(`Non-HTTPS ${label} URL for project "${project.title}" was omitted.`);
        continue;
      }

      const link = document.createElement("a");
      link.href = url.href;
      link.target = "_blank";
      link.rel = "noopener noreferrer";
      link.textContent = `${label} ↗`;
      if (project.trackingEnabled === true) {
        link.addEventListener("click", () => {
          recordProjectEvent(project.id, "project_outbound_click", true);
        });
      }
      linkList.append(link);
    }

    if (linkList.childElementCount > 0) {
      card.append(linkList);
    }
  }

  return card;
}

function renderProjects() {
  const matchingProjects = selectedCategory === "All"
    ? projects
    : projects.filter((project) => project.category === selectedCategory);

  projectGrid.replaceChildren(...matchingProjects.map(createProjectCard));
  emptyMessage.hidden = matchingProjects.length > 0 || projects.length === 0;
  observeProjectCards();
}

function createEventId() {
  if (window.crypto?.randomUUID) {
    return window.crypto.randomUUID();
  }
  if (window.crypto?.getRandomValues) {
    const bytes = window.crypto.getRandomValues(new Uint8Array(16));
    return [...bytes].map((value) => value.toString(16).padStart(2, "0")).join("");
  }
  return `${Date.now()}-${Math.random().toString(36).slice(2)}`;
}

function safeReferrerOrigin() {
  try {
    return document.referrer ? new URL(document.referrer).origin : "";
  } catch {
    return "";
  }
}

async function postAnalytics(path, event, keepalive = false) {
  if (!analyticsConsented) {
    return;
  }
  try {
    const response = await fetch(apiUrl(path), {
      method: "POST",
      credentials: "include",
      keepalive,
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
      },
      body: JSON.stringify(event),
    });
    if (!response.ok) {
      console.debug(`Analytics event was not accepted (HTTP ${response.status}).`);
    }
  } catch {
    console.debug("Analytics endpoint is unavailable.");
  }
}

function recordPortfolioView() {
  postAnalytics("/api/analytics/visitor", {
    eventId: createEventId(),
    path: window.location.pathname,
    referrer: safeReferrerOrigin(),
  });
}

function recordProjectEvent(projectId, eventType, keepalive = false) {
  postAnalytics("/api/analytics/project-visit", {
    eventId: createEventId(),
    projectId,
    eventType,
    path: window.location.pathname,
    referrer: safeReferrerOrigin(),
  }, keepalive);
}

function trackProjectCard(card) {
  if (!analyticsConsented) {
    return;
  }
  const projectId = card.dataset.projectId;
  if (!projectId || trackedProjectCards.has(projectId)) {
    return;
  }
  const project = projects.find((item) => item.id === projectId);
  if (!project || project.trackingEnabled !== true) {
    return;
  }
  trackedProjectCards.add(projectId);
  recordProjectEvent(projectId, "project_card_view");
}

function observeProjectCards() {
  if (!analyticsConsented) {
    return;
  }
  const cards = projectGrid.querySelectorAll("[data-project-id]");
  if ("IntersectionObserver" in window) {
    if (!projectCardObserver) {
      projectCardObserver = new IntersectionObserver((entries, observer) => {
        for (const entry of entries) {
          if (entry.isIntersecting && entry.intersectionRatio >= 0.5) {
            trackProjectCard(entry.target);
            observer.unobserve(entry.target);
          }
        }
      }, { threshold: 0.5 });
    } else {
      projectCardObserver.disconnect();
    }
    for (const card of cards) {
      if (!trackedProjectCards.has(card.dataset.projectId)) {
        projectCardObserver.observe(card);
      }
    }
    return;
  }
  for (const card of cards) {
    const bounds = card.getBoundingClientRect();
    if (bounds.top < window.innerHeight && bounds.bottom > 0) {
      trackProjectCard(card);
    }
  }
}

async function getAnalyticsConsent() {
  try {
    const response = await fetch(apiUrl("/api/analytics/consent"), {
      credentials: "include",
      headers: { Accept: "application/json" },
    });
    if (!response.ok) {
      consentPanel.hidden = true;
      return;
    }
    const consent = await response.json();
    analyticsConsented = consent.consented === true;
    consentPanel.hidden = consent.decided === true;
    if (analyticsConsented) {
      recordPortfolioView();
      observeProjectCards();
    }
  } catch {
    consentPanel.hidden = true;
  }
}

async function saveAnalyticsConsent(granted) {
  for (const button of consentButtons) {
    button.disabled = true;
  }
  consentStatus.textContent = "Saving your choice…";
  try {
    const response = await fetch(apiUrl("/api/analytics/consent"), {
      method: "POST",
      credentials: "include",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
      },
      body: JSON.stringify({ granted }),
    });
    if (!response.ok) {
      throw new Error("Your privacy choice could not be saved.");
    }
    analyticsConsented = granted;
    consentPanel.hidden = true;
    if (granted) {
      recordPortfolioView();
      observeProjectCards();
    }
  } catch {
    consentStatus.textContent = "Your choice could not be saved. Please try again.";
  } finally {
    for (const button of consentButtons) {
      button.disabled = false;
    }
  }
}

document.querySelector("#analytics-accept").addEventListener("click", () => saveAnalyticsConsent(true));
document.querySelector("#analytics-decline").addEventListener("click", () => saveAnalyticsConsent(false));
privacySettings.addEventListener("click", async () => {
  if (analyticsConsented) {
    analyticsConsented = false;
    try {
      const response = await fetch(apiUrl("/api/analytics/consent"), {
        method: "DELETE",
        credentials: "include",
      });
      if (!response.ok) {
        throw new Error("Could not revoke analytics consent.");
      }
    } catch {
      consentStatus.textContent = "Could not reach the API to remove stored visitor identifiers. Tracking is paused on this page; retry when online.";
    }
  }
  consentPanel.hidden = false;
  document.querySelector("#analytics-accept").focus();
});

async function loadProjects() {
  projectGrid.setAttribute("aria-busy", "true");
  projectStatus.hidden = false;
  projectStatus.textContent = "Loading projects…";
  for (const button of filterButtons) {
    button.disabled = true;
  }

  try {
    const response = await fetch(apiUrl("/api/projects"), {
      headers: { Accept: "application/json" },
    });
    if (!response.ok) {
      throw new Error(`Project API returned HTTP ${response.status}.`);
    }

    const responseData = await response.json();
    if (!Array.isArray(responseData)) {
      throw new Error("The project API response must be a list.");
    }
    projects = responseData.map(normalizeProject);
    renderProjects();
    projectStatus.hidden = projects.length > 0;
    if (projects.length === 0) {
      projectStatus.textContent = "No project information is available yet.";
    }
  } catch (error) {
    console.error("Could not load projects.", error);
    projectGrid.replaceChildren();
    emptyMessage.hidden = true;
    projectStatus.replaceChildren(document.createTextNode("Projects could not be loaded. Check your connection and try again. "));

    const retryButton = document.createElement("button");
    retryButton.className = "project-retry";
    retryButton.type = "button";
    retryButton.textContent = "Retry";
    retryButton.addEventListener("click", loadProjects);
    projectStatus.append(retryButton);
  } finally {
    projectGrid.setAttribute("aria-busy", "false");
    for (const button of filterButtons) {
      button.disabled = false;
    }
  }
}

for (const button of filterButtons) {
  button.addEventListener("click", () => {
    selectedCategory = button.dataset.filter;
    for (const filterButton of filterButtons) {
      const isActive = filterButton === button;
      filterButton.classList.toggle("is-active", isActive);
      filterButton.setAttribute("aria-pressed", String(isActive));
    }

    renderProjects();
  });
}

function setContactStatus(message, state) {
  contactFormStatus.textContent = message;
  contactFormStatus.dataset.state = state;
}

contactForm.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!contactForm.reportValidity()) {
    return;
  }

  const formData = new FormData(contactForm);
  const message = {
    name: String(formData.get("name") || ""),
    email: String(formData.get("email") || ""),
    message: String(formData.get("message") || ""),
  };
  const buttonText = [...contactSubmit.childNodes].find((node) => node.nodeType === Node.TEXT_NODE);
  contactSubmit.disabled = true;
  if (buttonText) {
    buttonText.nodeValue = "Sending… ";
  }
  setContactStatus("", "");

  try {
    const response = await fetch(apiUrl("/api/contact"), {
      method: "POST",
      headers: {
        Accept: "application/json",
        "Content-Type": "application/json",
      },
      body: JSON.stringify(message),
    });
    let responseData;
    try {
      responseData = await response.json();
    } catch {
      responseData = null;
    }

    if (!response.ok) {
      const apiMessage = responseData?.error?.message;
      throw new Error(typeof apiMessage === "string" ? apiMessage : "Your message could not be sent. Please try again later.");
    }
    if (typeof responseData?.message !== "string") {
      throw new Error("The server returned an unexpected response. Please try again later.");
    }

    contactForm.reset();
    setContactStatus(responseData.message, "success");
  } catch (error) {
    console.error("Contact form submission failed.", error);
    setContactStatus(
      error instanceof TypeError
        ? "Could not reach the API. Please try again later."
        : error.message,
      "error",
    );
  } finally {
    contactSubmit.disabled = false;
    if (buttonText) {
      buttonText.nodeValue = "Send message ";
    }
  }
});

document.querySelector("#current-year").textContent = String(new Date().getFullYear());
loadProjects();
getAnalyticsConsent();
