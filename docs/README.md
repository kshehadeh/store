# store-docs

The one-page documentation site for `store`, built with Next.js as a static
export and deployed to Vercel as the `store-docs` project.

```sh
bun install
bun run dev      # http://localhost:3000
bun run build    # static output in out/
```

Content lives in `app/page.tsx`; the terminal theme is in `app/globals.css`.

## Deploying

The Vercel project `store-docs` uses this folder as its **Root Directory**
(`docs`). Install and build commands come from `vercel.json`. To create it
from the CLI:

```sh
cd docs
vercel link --project store-docs   # create the project when prompted
vercel --prod
```

Then set **Settings → General → Root Directory** to `docs` so Git pushes
deploy automatically.
