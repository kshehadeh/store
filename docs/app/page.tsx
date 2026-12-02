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
  ["store", "Open the two-pane browser to pull, add, edit, rename, or delete items."],
  ["store delete NAME", "Delete one item after you type yes."],
  ["store connection add|list|default|remove", "Manage named vault connections."],
  ["store status", "Check configuration, sign-in, and vault access."],
  ["store update [--check]", "Install the latest verified release in place."],
];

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
          </ul>
          <Term
            lines={[
              "store setup --vault Shared --account my.1password.com",
              "store status   # read-only; exits nonzero if something is wrong",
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
