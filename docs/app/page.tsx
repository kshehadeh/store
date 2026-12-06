const REPO = "https://github.com/kshehadeh/store";

const BANNER = String.raw`
     _
 ___| |_ ___  _ __ ___
/ __| __/ _ \| '__/ _ \
\__ \ || (_) | | |  __/
|___/\__\___/|_|  \___|
`;

type Line = string | { c: string } | { out: string };

function Term({ lines }: { lines: Line[] }) {
  return (
    <pre className="term">
      {lines.map((line, i) => {
        if (line === "") {
          return <div key={i}>{" "}</div>;
        }
        if (typeof line === "string") {
          return (
            <div key={i} className="ps">
              {line}
            </div>
          );
        }
        if ("c" in line) {
          return (
            <div key={i} className="c">
              # {line.c}
            </div>
          );
        }
        return (
          <div key={i} className="out">
            {line.out}
          </div>
        );
      })}
    </pre>
  );
}

const commands: [string, string][] = [
  ["store keep PATH --name NAME", "Store a file byte-for-byte, or a folder as a ZIP."],
  ["store keep --text --name NAME", "Store text from stdin or a hidden prompt."],
  ["store list [--tag T]... [--json]", "List discoverable items. Never reads secret values."],
  ["store pull [NAME | --tag T | --id ID]", "Pull an item by name, tags, or ID — or pick from a list."],
  ["store", "Open the two-pane browser to pull, add, replace, edit, rename, or delete items."],
  ["store delete NAME", "Delete one item after you type yes."],
  ["store connection add|list|default|remove", "Manage named vault connections."],
  ["store agent list|set|show|clear", "Find installed coding agents and choose one for batch renames."],
  ["store status", "Check configuration, sign-in, and vault access."],
  ["store update [--check]", "Install the latest verified release in place."],
];

const keys: [string, string][] = [
  ["type", "Filter the list."],
  ["↑ ↓", "Move the selection."],
  ["Enter", "Pull the selected item."],
  ["Ctrl-N", "Add a file, folder, or text."],
  ["Ctrl-U", "Replace the content of a store-managed item."],
  ["Ctrl-E", "Edit the description and store tags."],
  ["Tab", "Mark or unmark the item for a batch rename."],
  ["Ctrl-A", "Mark or unmark every item the filter shows."],
  ["Ctrl-R", "Rename the item, or ask the coding agent to rename the marked items."],
  ["Ctrl-D", "Delete the item after you type yes."],
  ["PgUp PgDn", "Scroll the details pane."],
  ["Esc", "Clear the filter, then the marks; close a modal; or quit."],
];

function Shot({ src, alt, caption }: { src: string; alt: string; caption: string }) {
  return (
    <figure className="shot">
      <img src={src} alt={alt} width={1024} loading="lazy" />
      <figcaption>{caption}</figcaption>
    </figure>
  );
}

export default function Home() {
  return (
    <main className="window">
      <div className="titlebar" aria-hidden="true">
        <span className="dot r" />
        <span className="dot y" />
        <span className="dot g" />
        <span className="title">store — zsh — 88×40</span>
      </div>

      <div className="screen">
        <nav className="menu" aria-label="Sections">
          <a href="#what">what</a>
          <a href="#install">install</a>
          <a href="#setup">setup</a>
          <a href="#usage">usage</a>
          <a href="#tui">browser</a>
          <a href="#contribute">contribute</a>
          <a href={REPO}>github</a>
        </nav>

        <pre className="banner" aria-label="store">
          {BANNER}
        </pre>
        <p className="tagline">
          Keep files, folders, and text in a secure vault. Pull them on any other computer with access
          to the same vault.
        </p>

        <section id="what">
          <h2>what is this</h2>
          <p>
            <code>store</code> is a small CLI that puts a file, a folder, or a piece of text into your
            password manager&apos;s vault, and gets it back out somewhere else. Think <code>.env</code>{" "}
            files, SSH configs, dotfile folders, and tokens you need on more than one machine.
          </p>
          <Term
            lines={[
              { c: "computer A" },
              "store keep ~/.env --name root-env --tag project/api",
              "",
              { c: "computer B" },
              "store pull root-env --to ~/.env",
            ]}
          />
          <ul>
            <li>
              <strong>1Password</strong> is the first supported provider. The core is provider-neutral, so
              Bitwarden, LastPass, and others can be added as adapters.
            </li>
            <li>Transfers are explicit snapshots, not background sync.</li>
            <li>
              Everything is driven by vault tags under <code>store/</code> — tag an existing item by hand
              and it shows up too.
            </li>
            <li>
              Pulls never overwrite existing files, and downloads are staged privately before being moved
              into place.
            </li>
            <li>Setup saves only identifiers (provider, account, vault). No passwords or tokens.</li>
          </ul>
        </section>

        <section id="install">
          <h2>install</h2>
          <p>
            Runs on macOS and Linux (amd64 and arm64). Requires the{" "}
            <a href="https://developer.1password.com/docs/cli/get-started/">1Password CLI</a> (
            <code>op</code>).
          </p>

          <h3>Homebrew (recommended)</h3>
          <Term
            lines={[
              "brew install --cask kshehadeh/tap/store",
              "brew install --cask 1password-cli   # if you don't have op yet",
              "store --version",
            ]}
          />
          <p>
            On macOS the cask installs a binary signed with a Developer ID and notarized by Apple.
          </p>

          <h3>Download a release</h3>
          <p>
            Every <a href={`${REPO}/releases`}>GitHub release</a> has a <code>.tar.gz</code> per platform
            plus <code>checksums.txt</code>. On an Apple Silicon Mac:
          </p>
          <Term
            lines={[
              "version=0.7.0",
              'curl -LO "https://github.com/kshehadeh/store/releases/download/v$version/store_${version}_darwin_arm64.tar.gz"',
              'curl -LO "https://github.com/kshehadeh/store/releases/download/v$version/checksums.txt"',
              "shasum -a 256 -c --ignore-missing checksums.txt",
              'tar xzf "store_${version}_darwin_arm64.tar.gz" store',
              "install -m 0755 store ~/.local/bin/store",
            ]}
          />
          <p>
            Use <code>darwin_amd64</code>, <code>linux_amd64</code>, or <code>linux_arm64</code> for other
            platforms.
          </p>

          <h3>From source</h3>
          <Term lines={[{ c: "requires Go 1.26+" }, "go install github.com/kshehadeh/store/cmd/store@latest"]} />

          <h3>Staying current</h3>
          <Term
            lines={[
              "store update           # verifies checksums, replaces the binary in one step",
              "store update --check   # only report whether a newer release exists",
            ]}
          />
        </section>

        <section id="setup">
          <h2>set up each computer</h2>
          <ul>
            <li>
              Sign in to the 1Password CLI — easiest is <em>Settings → Developer → Integrate with 1Password
              CLI</em> in the app.
            </li>
            <li>
              Run <code>store setup</code> and choose the account and vault.{" "}
              <strong>Pick the same vault on every computer.</strong>
            </li>
            <li>
              Run <code>store status</code> to confirm everything works.
            </li>
            <li>
              Optional: run <code>store agent set</code> to pick a coding agent for{" "}
              <a href="#batch-rename">batch renames</a>.
            </li>
          </ul>
          <Term
            lines={[
              "store setup --vault Shared --account my.1password.com",
              "store status   # read-only; exits nonzero if something is wrong",
              "store agent set   # optional: choose an installed coding agent",
            ]}
          />
        </section>

        <section id="usage">
          <h2>usage</h2>
          <table>
            <thead>
              <tr>
                <th>command</th>
                <th>what it does</th>
              </tr>
            </thead>
            <tbody>
              {commands.map(([cmd, desc]) => (
                <tr key={cmd}>
                  <td>
                    <code>{cmd}</code>
                  </td>
                  <td>{desc}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p>
            Text is written to stdout exactly as stored, so it pipes cleanly:{" "}
            <code>pbpaste | store keep --text --name token</code>. The full reference lives in the{" "}
            <a href={`${REPO}#readme`}>README</a>.
          </p>
        </section>

        <section id="tui">
          <h2>the browser</h2>
          <p>
            Run <code>store</code> with no command (or <code>store tui</code>) to open a two-pane browser
            for every stored item. The list is on the left. The right pane shows the selection&apos;s
            metadata. It never reads secret values until you pull.
          </p>
          <Shot src="/tui/browser.png" alt="The store browser listing five items, with details for api-env" caption="Every discoverable item in the vault, with type, host, source, and tags." />

          <h3>Filter as you type</h3>
          <p>
            Start typing to narrow the list. There is no search mode to enter. Esc clears the filter, then
            any marked items, and pressing Esc again quits.
          </p>
          <p>
            Type <code>tag:project/api</code> to filter by tag, or combine tags with text:
            {" "}<code>env tag:project tag:meta/type/file</code>. Every tag must match.
            Short tags and full <code>store/</code> tags work, and parent tags match whole
            segments, so <code>project</code> matches <code>project/api</code> but not
            {" "}<code>projectile</code>. On the command line, use
            {" "}<code>store list --tag project --tag meta/type/file</code>.
          </p>
          <Shot src="/tui/filter.png" alt="The browser filtered to items matching api" caption="Typing api keeps github-token and api-env." />

          <h3>Pull without leaving</h3>
          <p>
            Enter pulls the selection. Files and folders ask for a destination in a modal and show the
            full saved path. Text opens in a scrollable result modal. Press <code>c</code> there to copy
            it to the clipboard.
          </p>
          <Shot src="/tui/pull-text.png" alt="A result modal showing pulled text with copy, scroll, and close hints" caption="Pulled text stays inside the browser; c copies it." />

          <h3>Add, edit, and manage</h3>
          <p>
            Ctrl-N adds a file, folder, or text. Files and folders come from a picker that starts in the
            current directory, and text is hidden as you type. You then set the name, description, and
            tags. Adding never replaces an existing item.
          </p>
          <Shot src="/tui/add.png" alt="The Add item modal offering File, Folder, or Text" caption="Ctrl-N: choose what to add." />
          <p>
            Ctrl-E edits the description and store tags. Automatic <code>store/meta/</code> tags and tags
            from 1Password are kept.
          </p>
          <Shot src="/tui/edit.png" alt="The edit modal with description and store tags fields" caption="Ctrl-E: Tab switches fields, Enter saves." />

          <h3 id="batch-rename">Batch rename with a coding agent</h3>
          <p>
            Mark items with Tab (or Ctrl-A for everything the filter shows), then press Ctrl-R. Add optional
            guidance such as &ldquo;kebab-case, prefix with the project&rdquo; (store remembers it for next
            time), and store asks your coding agent for consistent names. A review modal lists each <code>old → new</code> suggestion. Names
            that clash are flagged and start unchecked. Space unchecks a suggestion, Enter renames the rest,
            and Esc cancels.
          </p>
          <p>
            store knows Claude Code, Codex, Gemini CLI, Factory Droid, GitHub Copilot, Cursor, OpenCode,
            goose, Qwen Code, Auggie, Kimi Code, and Mistral Vibe by name. It finds the installed ones and
            explains how to install the rest. Any other{" "}
            <a href="https://agentclientprotocol.com">Agent Client Protocol</a> agent works by its full
            command line.
          </p>
          <Term
            lines={[
              "store agent list         # installed agents, and how to install the rest",
              "store agent set          # choose from the installed agents",
              "store agent set claude   # or set one by name",
              "store agent show         # the command store will run",
            ]}
          />
          <ul>
            <li>
              The agent gets each marked item&apos;s name, type, tags, host, source path, file name, field
              labels, and description, plus the other item names for context. Never a secret value.
            </li>
            <li>
              It runs in an empty temporary directory with no file or terminal access from store, and store
              rejects every tool it asks to use.
            </li>
            <li>
              Each rename is skipped if the item changed since the suggestion, and one failure never stops
              the others.
            </li>
          </ul>

          <table>
            <thead>
              <tr>
                <th>key</th>
                <th>action</th>
              </tr>
            </thead>
            <tbody>
              {keys.map(([key, desc]) => (
                <tr key={key}>
                  <td>
                    <code>{key}</code>
                  </td>
                  <td>{desc}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <p>
            Actions run while the browser stays open, and Ctrl-C quits at any time. On narrow terminals the
            panes stack vertically.
          </p>
        </section>

        <section id="contribute">
          <h2>contribute</h2>
          <p>
            Issues and pull requests are welcome at <a href={REPO}>github.com/kshehadeh/store</a>. Good
            places to start: a new provider adapter, a bug you hit, or docs that confused you.
          </p>
          <Term
            lines={[
              "git clone https://github.com/kshehadeh/store.git && cd store",
              "go install github.com/go-task/task/v3/cmd/task@v3.54.0",
              "task check            # formatting, modules, race tests, vet, build",
              "go run ./cmd/store status",
            ]}
          />
          <ul>
            <li>
              Tests run against a simulated 1Password CLI (<code>internal/testsupport/fakeop</code>) —
              they never touch a real vault.
            </li>
            <li>
              New providers implement the vault interface in <code>internal/provider/</code> and register
              in <code>internal/providers/</code>.
            </li>
            <li>
              New coding agents are a few lines in <code>internal/acp/presets.go</code>, using the command
              from the <a href="https://agentclientprotocol.com/get-started/agents">ACP agent registry</a>.
            </li>
            <li>
              Run <code>task check</code> before opening a PR; CI runs the same checks on macOS and Linux.
            </li>
          </ul>
          <p>
            <a href={`${REPO}/issues`}>issues</a> · <a href={`${REPO}/pulls`}>pull requests</a> ·{" "}
            <a href={`${REPO}/releases`}>releases</a>
          </p>
        </section>

        <div className="prompt-line">
          <span className="user">you@machine</span>:~$ store keep<span className="cursor" />
        </div>
      </div>
    </main>
  );
}
