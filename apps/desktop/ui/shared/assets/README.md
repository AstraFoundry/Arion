# UI assets

| File | Source | Regenerate |
| --- | --- | --- |
| `mark.png` | `resources/icon.png`, rendered by `cmd/arion-icon` | `go run ./cmd/arion-icon resources/icon.png && sips -Z 128 resources/icon.png --out ui/shared/assets/mark.png` (from `apps/desktop`) |
| `astrafoundry.png` | AstraFoundry organization avatar from GitHub (`https://avatars.githubusercontent.com/u/283552033?s=128`) | `curl -sL 'https://avatars.githubusercontent.com/u/283552033?v=4&s=128' -o astrafoundry.png` |
| `feishu.png` | Feishu's colored logo, the icon `www.feishu.cn` serves (`https://p16-hera-overseas.larksuitecdn.com/tos-mya-i-lojyj5t9n9/9b87226605154fb7b8141a9c94de22e9.png~tplv-lojyj5t9n9-origin.image`, 700 px). Feishu publishes no license for it; it is a ByteDance trademark used only to link to the Arion Feishu group | `sips -Z 96 <download> --out feishu.png` |
| `powercontext.png` | PowerContext's app icon, `desktop/src-tauri/icons/icon.png` in [oceanbase/powercontext](https://github.com/oceanbase/powercontext) at `e1dc57bd` (Apache-2.0 repository; the mark is OceanBase's), used only to name the PowerContext memory gateway | `sips -Z 96 <download> --out powercontext.png` |
| `nowledge.png` | Nowledge Mem's app icon, `static/nowledge-mem-icon-512x512.png` in [nowledge-co/community](https://github.com/nowledge-co/community) at `6094d314`. Nowledge publishes no license for it; it is Nowledge's mark used only to name the Nowledge Mem memory gateway | `sips -Z 96 -s format png <download> --out nowledge.png` |
| `contributors/` | GitHub's contributor list for `AstraFoundry/Arion` (bots excluded, GitHub's order) and each avatar at 96 px; `contributors.json` records each avatar's SHA-256 | `pnpm contributors:update` (`GITHUB_TOKEN` optional) |
| `backdrop.jpg` | "Flowers falling" by Roma Kaiuk, [Unsplash](https://unsplash.com/photos/a-group-of-pink-flowers-z51SGO5m5ec), Unsplash License | Downscaled to 800×1000, JPEG quality 78: `sips -s format jpeg -s formatOptions 78 -Z 1000 <original> --out backdrop.jpg` |

The Unsplash License allows commercial use without permission or attribution. Photos used as illustration backdrops must already be soft (motion blur or shallow focus) so the mock UI above them stays the subject. Keep each under 200 KB.
