// Turns what Markdown makes into what the pages need:
//
// - a code block gets a label and a copy button. Words after the language set them:
//     ```js title="server.js" tab="Node"
//   Blocks with a `tab` that follow each other become one set of tabs.
//   `prose` is for text to read, like a prompt: it wraps.
// - a quote (>) becomes a warning box
// - tables can scroll sideways, and M-PESA never breaks in two
const el = (tagName, properties, children = []) => ({ type: "element", tagName, properties, children });
const text = (value) => ({ type: "text", value });
const icon = (name, size) =>
  el("svg", { ariaHidden: "true", width: size, height: size, className: ["icon"] }, [
    el("use", { href: `/icons.svg#${name}` }),
  ]);

const labels = { bash: "Run in a terminal", http: "Request", json: "JSON" };

function codeBlock(pre) {
  const code = pre.children.find((c) => c.tagName === "code");
  const language = (code.properties.className || []).map(String).find((c) => c.startsWith("language-"))?.slice(9);
  const meta = code.data?.meta || "";
  const set = Object.fromEntries([...meta.matchAll(/(\w+)="([^"]*)"/g)].map((m) => [m[1], m[2]]));
  const prose = /\bprose\b/.test(meta);
  const title = set.title || labels[language] || "Example";
  code.children = [text(code.children.map((c) => c.value).join("").replace(/\n$/, ""))];
  code.properties = {};
  const box = el("div", { className: ["code", "dark"], dataCode: true }, [
    el("div", { className: ["code-top"] }, [
      el("span", {}, [text(title)]),
      el("button", { type: "button", className: ["copy", "needs-js"], dataCopy: true }, [
        icon("copy", 16),
        el("span", {}, [text("Copy")]),
      ]),
    ]),
    // A scrolling box has to be reachable by keyboard, so it needs a name too.
    el("pre", prose ? { className: ["prose-code"] } : { tabIndex: 0, role: "region", ariaLabel: title }, [code]),
  ]);
  return { box, tab: set.tab };
}

function tabs(group) {
  const label = "Choose one";
  return el("div", { className: ["tabs"], dataTabs: true }, [
    el(
      "div",
      { className: ["tab-list", "needs-js"], role: "group", ariaLabel: label },
      group.map(({ tab }, i) => el("button", { type: "button", ariaPressed: i === 0 ? "true" : "false" }, [text(tab)])),
    ),
    ...group.map(({ box, tab }, i) =>
      el("div", { className: ["tab"], dataOn: i === 0 ? true : undefined }, [
        el("p", { className: ["tab-name", "no-js"] }, [text(tab)]),
        box,
      ]),
    ),
  ]);
}

function walk(node) {
  if (!node.children || node.tagName === "code") return;
  const out = [];
  let group = null;
  for (const child of node.children) {
    if (child.tagName === "pre") {
      const block = codeBlock(child);
      if (block.tab) {
        if (group) group.push(block);
        else out.push({ group: (group = [block]) });
        continue;
      }
      out.push(block.box);
    } else if (child.tagName === "table") {
      walk(child);
      out.push(el("div", { className: ["table"] }, [child]));
    } else if (child.tagName === "blockquote") {
      walk(child);
      out.push(el("div", { className: ["note"] }, [icon("warn", 20), el("div", {}, child.children)]));
    } else if (child.type === "text" && child.value.includes("M-PESA")) {
      child.value.split(/(M-PESA)/).forEach((part) => {
        if (part) out.push(part === "M-PESA" ? el("span", { className: ["nb"] }, [text(part)]) : text(part));
      });
    } else {
      if (child.type === "text" && !child.value.trim() && group) continue; // blank lines between tabs
      walk(child);
      out.push(child);
    }
    group = null;
  }
  node.children = out.map((c) => (c.group ? tabs(c.group) : c));
}

export function docs() {
  return walk;
}
