const form = document.querySelector("#search-form");
const input = document.querySelector("#query");
const status = document.querySelector("#status");
const results = document.querySelector("#results");

const suggestionBox = document.querySelector("#suggestions");
const expansionBox = document.querySelector("#expansion");
const inspector = document.querySelector("#inspector");
const executionPlan = document.querySelector("#execution-plan");

const rank = document.querySelector("#rank");
const mode = document.querySelector("#mode");
const strategy = document.querySelector("#strategy");
const limit = document.querySelector("#limit");
const exactCount = document.querySelector("#exact-count");

const SUGGESTION_DELAY = 120;
const SUGGESTION_LIMIT = 5;

let activeController = null;
let requestGeneration = 0;

let suggestionController = null;
let suggestionGeneration = 0;
let suggestionTimer = null;

let suggestions = [];
let selectedSuggestion = -1;

function syncControls() {
    const advancedAllowed =
        rank.value === "bm25" &&
        mode.value === "or" &&
        !exactCount.checked;

    const groupedAndPossible = mode.value === "and";

    for (const option of strategy.options) {
        const optimized = [
            "maxscore",
            "wand",
            "blockmax"
        ].includes(option.value);

        option.disabled =
            (optimized && !advancedAllowed) ||
            (option.value === "daat" && groupedAndPossible);
    }

    const selected = strategy.selectedOptions[0];

    if (selected?.disabled) {
        strategy.value = "auto";
    }
}

rank.addEventListener("change", syncControls);
mode.addEventListener("change", syncControls);
exactCount.addEventListener("change", syncControls);

syncControls();

function hideSuggestions() {
    suggestions = [];
    selectedSuggestion = -1;

    suggestionBox.replaceChildren();
    suggestionBox.hidden = true;

    input.setAttribute("aria-expanded", "false");
    input.removeAttribute("aria-activedescendant");
}

function cancelSuggestions() {
    ++suggestionGeneration;

    clearTimeout(suggestionTimer);
    suggestionTimer = null;

    suggestionController?.abort();
    suggestionController = null;

    hideSuggestions();
}

async function fetchSuggestions(query, generation) {
    if (generation !== suggestionGeneration) return;

    const controller = new AbortController();

    suggestionController = controller;

    const params = new URLSearchParams({
        q: query,
        k: String(SUGGESTION_LIMIT)
    });

    try {
        const response = await fetch(
            `/suggest?${params}`,
            {
                signal: controller.signal,
                cache: "no-store"
            }
        );

        if (!response.ok) {
            throw new Error(
                `Suggestion request failed: ${response.status}`
            );
        }

        const data = await response.json();

        if (generation !== suggestionGeneration) return;
        if (input.value !== query) return;

        renderSuggestions(
            (data.suggestions ?? []).filter(
                item =>
                    item.query.toLowerCase() !==
                    query.toLowerCase()
            )
        );
    } catch (error) {
        if (generation !== suggestionGeneration) return;
        if (error.name === "AbortError") return;

        hideSuggestions();
    } finally {
        if (suggestionController === controller) {
            suggestionController = null;
        }
    }
}

function renderSuggestions(items) {
    suggestions = items;
    selectedSuggestion = -1;

    const fragment = document.createDocumentFragment();

    items.forEach((suggestion, index) => {
        const option = document.createElement("div");

        option.id = `suggestion-${index}`;
        option.className = "suggestion";

        option.setAttribute("role", "option");
        option.setAttribute("aria-selected", "false");

        option.textContent = suggestion.query;

        option.addEventListener("pointerdown", event => {
            event.preventDefault();
        });

        option.addEventListener("click", () => {
            acceptSuggestion(index);
        });

        fragment.append(option);
    });

    suggestionBox.replaceChildren(fragment);

    suggestionBox.hidden = items.length === 0;

    input.setAttribute(
        "aria-expanded",
        String(items.length > 0)
    );
}

function selectSuggestion(index) {
    if (!suggestions.length) return;

    selectedSuggestion =
        (index + suggestions.length) %
        suggestions.length;

    for (let i = 0; i < suggestionBox.children.length; i++) {
        const selected = i === selectedSuggestion;
        const option = suggestionBox.children[i];

        option.classList.toggle("selected", selected);

        option.setAttribute(
            "aria-selected",
            String(selected)
        );
    }

    input.setAttribute(
        "aria-activedescendant",
        `suggestion-${selectedSuggestion}`
    );

    suggestionBox.children[selectedSuggestion]
        ?.scrollIntoView({
            block: "nearest"
        });
}

function acceptSuggestion(index) {
    const suggestion = suggestions[index];

    if (!suggestion) return;

    input.value = suggestion.query;

    cancelSuggestions();

    form.requestSubmit();
}

function scheduleSuggestions() {
    cancelSuggestions();

    const query = input.value;

    if (query.trim().length < 2) return;
    if ([...query].length > 256) return;

    const generation = suggestionGeneration;

    suggestionTimer = setTimeout(() => {
        fetchSuggestions(query, generation);
    }, SUGGESTION_DELAY);
}

input.addEventListener("input", event => {
    if (event.isComposing) return;

    scheduleSuggestions();
});

input.addEventListener("compositionstart", () => {
    cancelSuggestions();
});

input.addEventListener("compositionend", () => {
    scheduleSuggestions();
});

input.addEventListener("keydown", event => {
    if (event.isComposing) return;

    if (event.key === "Escape") {
        event.preventDefault();
        cancelSuggestions();
        return;
    }

    if (suggestionBox.hidden) return;

    switch (event.key) {
        case "ArrowDown":
            event.preventDefault();

            selectSuggestion(
                selectedSuggestion + 1
            );

            break;

        case "ArrowUp":
            event.preventDefault();

            selectSuggestion(
                selectedSuggestion < 0
                    ? suggestions.length - 1
                    : selectedSuggestion - 1
            );

            break;

        case "Enter":
            if (selectedSuggestion >= 0) {
                event.preventDefault();

                acceptSuggestion(
                    selectedSuggestion
                );
            }

            break;

        case "Tab":
            cancelSuggestions();
            break;
    }
});

document.addEventListener("pointerdown", event => {
    if (
        event.target !== input &&
        !suggestionBox.contains(event.target)
    ) {
        cancelSuggestions();
    }
});

input.addEventListener("blur", () => {
    cancelSuggestions();
});

function buildSearchParams(query) {
    return new URLSearchParams({
        q: query,
        k: limit.value,
        rank: rank.value,
        mode: mode.value,
        strategy: strategy.value,
        exact_count: String(exactCount.checked)
    });
}

async function search(query, signal) {
    const params = buildSearchParams(query);
    const start = performance.now();

    const response = await fetch(
        `/search?${params}`,
        {
            signal,
            cache: "no-store"
        }
    );

    const data = await response.json();

    if (!response.ok) {
        throw new Error(
            typeof data.error === "string"
                ? data.error
                : `Search failed: HTTP ${response.status}`
        );
    }

    return {
        data,
        duration: performance.now() - start
    };
}

function safeURL(value) {
    if (!value) return null;

    try {
        const url = new URL(value);

        if (
            url.protocol !== "http:" &&
            url.protocol !== "https:"
        ) {
            return null;
        }

        return url.href;
    } catch {
        return null;
    }
}

function renderResults(data, duration, start) {
    const fragment = document.createDocumentFragment();

    for (const hit of data.results ?? []) {
        const article = document.createElement("article");

        const title = document.createElement("h2");
        const url = safeURL(hit.url);

        if (url) {
            const link = document.createElement("a");

            link.href = url;
            link.target = "_blank";
            link.rel = "noopener noreferrer";

            link.textContent =
                hit.title || `Document ${hit.doc_id}`;

            title.append(link);
        } else {
            title.textContent =
                hit.title || `Document ${hit.doc_id}`;
        }

        article.append(title);

        if (url) {
            const address = document.createElement("p");

            address.className = "result-url";
            address.textContent = url;

            article.append(address);
        }

        const score = document.createElement("p");

        score.className = "result-score";

        score.textContent =
            `Score: ${Number(hit.score).toFixed(4)}`;

        article.append(score);
        fragment.append(article);
    }

    if (!fragment.childNodes.length) {
        const message = document.createElement("p");

        message.textContent =
            "No matching documents found.";

        fragment.append(message);
    }

    results.replaceChildren(fragment);

    const engineTime =
        (data.timings?.total_ns ?? 0) / 1_000_000;

    const count = data.total_matches ?? 0;

    const qualifier =
        data.total_matches_exact ? "" : "At least ";

    if (data.expanded) {
        const groups = (data.query_groups ?? []).map(
            group => group.length > 1
                ? `(${group.join(" OR ")})`
                : group[0]
        );

        expansionBox.textContent =
            `Expanded query: ${groups.join(
                ` ${mode.value.toUpperCase()} `
            )}`;

        expansionBox.hidden = false;
    } else {
        expansionBox.hidden = true;
        expansionBox.textContent = "";
    }

    executionPlan.textContent = JSON.stringify(
        {
            query: data.query,
            terms: data.terms,
            query_groups: data.query_groups,
            expanded: data.expanded,
            total_matches: data.total_matches,
            total_matches_exact: data.total_matches_exact,
            documents_scored: data.documents_scored,
            plan: data.plan,
            timings: data.timings
        },
        null,
        2
    );

    inspector.hidden = false;

    const totalDuration = performance.now() - start;

    status.textContent =
        `${qualifier}${count.toLocaleString()} matches · ` +
        `Engine: ${engineTime.toFixed(3)} ms · ` +
        `Request: ${duration.toFixed(3)} ms · ` +
        `Query-to-DOM: ${totalDuration.toFixed(3)} ms`;

    performance.measure("searchgo:query-to-dom", {
        start,
        end: performance.now()
    });
}

form.addEventListener("submit", async event => {
    event.preventDefault();

    const query = input.value.trim();

    if (!query) return;

    cancelSuggestions();
    activeController?.abort();

    syncControls();

    const controller = new AbortController();
    activeController = controller;

    const generation = ++requestGeneration;
    const start = performance.now();
    const submittedMode = mode.value;

    status.textContent = "Searching...";

    results.replaceChildren();

    expansionBox.hidden = true;
    inspector.hidden = true;

    performance.clearMeasures("searchgo:query-to-dom");

    try {
        const { data, duration } = await search(
            query,
            controller.signal
        );

        if (generation !== requestGeneration) return;

        renderResults(data, duration, start);

        if (data.expanded) {
            const groups = (data.query_groups ?? []).map(
                group => group.length > 1
                    ? `(${group.join(" OR ")})`
                    : group[0]
            );

            expansionBox.textContent =
                `Expanded query: ${groups.join(
                    ` ${submittedMode.toUpperCase()} `
                )}`;
        }
    } catch (error) {
        if (generation !== requestGeneration) return;
        if (error.name === "AbortError") return;

        status.textContent = error.message;
    } finally {
        if (activeController === controller) {
            activeController = null;
        }
    }
});

window.addEventListener("pagehide", () => {
    cancelSuggestions();
    activeController?.abort();
});