import { useEffect, useMemo, useState } from 'react'
import { ArrowDown, ArrowLeft, ArrowRight, BookOpen, Check, ChevronDown, ChevronRight, Cloud, Copy, ExternalLink, GitBranch, HardDrive, KeyRound, LockKeyhole, Menu, Moon, Server, Shield, Sun, Terminal, X, Zap } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card, CardContent } from '@/components/ui/card'

type Language = 'pl' | 'en'
type Channel = 'stable' | 'beta'
type DocId = 'quick-start' | 'security' | 'tailscale' | 'cloudflare' | 'operations' | 'troubleshooting' | 'releases' | 'architecture'
type ReleaseInfo = { stableTag: string | null; stableUrl: string | null; betaSha: string | null; betaUrl: string | null }

const repository = 'https://github.com/wmatewski/datilo'
const rawBase = 'https://raw.githubusercontent.com/wmatewski/datilo'
const apiBase = 'https://api.github.com/repos/wmatewski/datilo'

const docs: { id: DocId; icon: typeof BookOpen; pl: string; en: string }[] = [
  { id: 'quick-start', icon: Terminal, pl: 'Szybki start', en: 'Quick start' },
  { id: 'security', icon: Shield, pl: 'Bezpieczeństwo i HTTPS', en: 'Security & HTTPS' },
  { id: 'tailscale', icon: KeyRound, pl: 'Tailscale', en: 'Tailscale' },
  { id: 'cloudflare', icon: Cloud, pl: 'Cloudflare Tunnel', en: 'Cloudflare Tunnel' },
  { id: 'operations', icon: HardDrive, pl: 'Dane i aktualizacje', en: 'Data & updates' },
  { id: 'troubleshooting', icon: Zap, pl: 'Rozwiązywanie problemów', en: 'Troubleshooting' },
  { id: 'releases', icon: BookOpen, pl: 'Wersje i kanały', en: 'Releases & channels' },
  { id: 'architecture', icon: Server, pl: 'Architektura', en: 'Architecture' },
]

const text = (language: Language, pl: string, en: string) => language === 'pl' ? pl : en

function readHash(): string {
  return window.location.hash.replace(/^#\/?/, '')
}

function detectLanguage(): Language {
  const saved = localStorage.getItem('datilo-site-language')
  if (saved === 'pl' || saved === 'en') return saved
  return navigator.language.toLowerCase().startsWith('pl') ? 'pl' : 'en'
}

function useTheme() {
  const [theme, setTheme] = useState<'light' | 'dark'>(() => document.documentElement.classList.contains('dark') ? 'dark' : 'light')
  useEffect(() => {
    const preference = window.matchMedia('(prefers-color-scheme: dark)')
    const update = () => {
      if (!localStorage.getItem('datilo-site-theme')) setTheme(preference.matches ? 'dark' : 'light')
    }
    preference.addEventListener('change', update)
    return () => preference.removeEventListener('change', update)
  }, [])
  useEffect(() => { document.documentElement.classList.toggle('dark', theme === 'dark') }, [theme])
  return { theme, toggle: () => setTheme((current) => {
    const next = current === 'dark' ? 'light' : 'dark'
    localStorage.setItem('datilo-site-theme', next)
    return next
  }) }
}

function useReleaseInfo() {
  const [releases, setReleases] = useState<ReleaseInfo>({ stableTag: null, stableUrl: null, betaSha: null, betaUrl: null })
  const [loaded, setLoaded] = useState(false)
  useEffect(() => {
    let active = true
    const cached = sessionStorage.getItem('datilo-site-releases')
    if (cached) {
      try { setReleases(JSON.parse(cached) as ReleaseInfo); setLoaded(true) } catch { sessionStorage.removeItem('datilo-site-releases') }
    }
    const headers = { Accept: 'application/vnd.github+json' }
    Promise.allSettled([
      fetch(`${apiBase}/releases/latest`, { headers }).then(async (response) => response.ok ? response.json() as Promise<{ tag_name: string; html_url: string }> : null),
      fetch(`${apiBase}/actions/workflows/container-beta.yml/runs?branch=main&status=success&per_page=1`, { headers }).then(async (response) => response.ok ? response.json() as Promise<{ workflow_runs: { head_sha: string; html_url: string }[] }> : null),
    ]).then(([stableResult, betaResult]) => {
      if (!active) return
      const stable = stableResult.status === 'fulfilled' ? stableResult.value : null
      const beta = betaResult.status === 'fulfilled' ? betaResult.value : null
      const next = {
        stableTag: stable?.tag_name ?? null,
        stableUrl: stable?.html_url ?? null,
        betaSha: beta?.workflow_runs?.[0]?.head_sha ?? null,
        betaUrl: beta?.workflow_runs?.[0]?.html_url ?? null,
      }
      setReleases(next)
      setLoaded(true)
      sessionStorage.setItem('datilo-site-releases', JSON.stringify(next))
    })
    return () => { active = false }
  }, [])
  return { releases, loaded }
}

function Logo() {
  return <a className="site-logo" href="#" aria-label="Datilo home"><span className="site-logo-mark"><Server aria-hidden="true" /></span><span>Datilo</span></a>
}

function Header({ language, setLanguage, theme, toggleTheme, isDocs }: { language: Language; setLanguage: (language: Language) => void; theme: 'light' | 'dark'; toggleTheme: () => void; isDocs: boolean }) {
  const [menuOpen, setMenuOpen] = useState(false)
  return <header className="site-header"><div className="site-header-inner">
    <Logo />
    <nav className={`site-nav ${menuOpen ? 'is-open' : ''}`} aria-label={text(language, 'Nawigacja główna', 'Main navigation')}>
      <a href={isDocs ? '#/' : '#product'} onClick={() => setMenuOpen(false)}>{text(language, 'Produkt', 'Product')}<ChevronDown size={14} /></a>
      <a href="#/docs/quick-start" onClick={() => setMenuOpen(false)}>{text(language, 'Dokumentacja', 'Documentation')}</a>
      <a href={repository} target="_blank" rel="noreferrer" onClick={() => setMenuOpen(false)}>GitHub <ExternalLink size={14} /></a>
    </nav>
    <div className="site-actions">
      <div className="language-switch" aria-label={text(language, 'Wybierz język', 'Choose language')}>
        <Button size="xs" variant={language === 'pl' ? 'secondary' : 'ghost'} onClick={() => setLanguage('pl')} aria-pressed={language === 'pl'}>PL</Button>
        <Button size="xs" variant={language === 'en' ? 'secondary' : 'ghost'} onClick={() => setLanguage('en')} aria-pressed={language === 'en'}>EN</Button>
      </div>
      <Button variant="ghost" size="icon" onClick={toggleTheme} aria-label={text(language, 'Zmień motyw', 'Toggle color theme')} title={theme === 'dark' ? 'Light theme' : 'Dark theme'}>
        {theme === 'dark' ? <Sun /> : <Moon />}
      </Button>
      <Button className="mobile-menu-button" variant="ghost" size="icon" onClick={() => setMenuOpen(!menuOpen)} aria-label={menuOpen ? 'Close menu' : 'Open menu'}>{menuOpen ? <X /> : <Menu />}</Button>
    </div>
  </div></header>
}

function ProductPreview({ language }: { language: Language }) {
  return <div className="product-visual" aria-label={text(language, 'Podgląd menedżera plików Datilo', 'Preview of the Datilo file manager')}>
    <div className="visual-orbit orbit-one"/><div className="visual-orbit orbit-two"/>
    <div className="visual-cloud"><Cloud /></div>
    <div className="browser-window">
      <div className="browser-top"><div className="browser-dots"><i/><i/><i/></div><div className="browser-url">datilo · private workspace</div><div className="browser-avatar">D</div></div>
      <div className="app-preview">
        <aside className="preview-sidebar"><div className="preview-brand"><span className="site-logo-mark"><Server /></span>Datilo</div><div className="preview-nav active"><HardDrive />{text(language, 'Moje pliki', 'My files')}</div><div className="preview-nav"><Cloud />{text(language, 'Połączenia', 'Connections')}</div><div className="preview-nav"><Shield />{text(language, 'Prywatność', 'Privacy')}</div><div className="preview-storage"><span>STORAGE</span><strong>12.8 GB <small>/ 100 GB</small></strong><div><i/></div></div></aside>
        <div className="preview-main"><div className="preview-toolbar"><div><strong>{text(language, 'Moje pliki', 'My files')}</strong><span>{text(language, 'Twoja prywatna przestrzeń', 'Your private workspace')}</span></div><div className="preview-upload"><ArrowDown />{text(language, 'Prześlij', 'Upload')}</div></div><div className="preview-table-head"><span>{text(language, 'Nazwa', 'Name')}</span><span>{text(language, 'Rozmiar', 'Size')}</span><span>{text(language, 'Zmieniono', 'Modified')}</span></div>
          {[[text(language, 'Dokumenty', 'Documents'), 'folder', '—', 'dzisiaj'], [text(language, 'Zdjęcia', 'Photos'), 'folder', '—', 'wczoraj'], ['projekt.pdf', 'pdf', '2.4 MB', '11:20'], ['notatki.md', 'text', '18 KB', 'pon.']].map(([name, type, size, date]) => <div className="preview-row" key={name}><span className="preview-file"><i className={`file-icon ${type}`} />{name}</span><span>{size}</span><span>{date}</span></div>)}
        </div>
      </div>
    </div>
    <div className="visual-caption"><span className="caption-dot"/>{text(language, 'Twoja przestrzeń. Na Twoim serwerze.', 'Your workspace. On your server.')}</div>
  </div>
}

function InstallCommand({ language, channel, setChannel, releases, loaded, compact = false }: { language: Language; channel: Channel; setChannel: (channel: Channel) => void; releases: ReleaseInfo; loaded: boolean; compact?: boolean }) {
  const [copied, setCopied] = useState(false)
  const betaReady = Boolean(releases.betaSha)
  const stableReady = Boolean(releases.stableTag)
  const enabled = channel === 'beta' ? betaReady : stableReady
  const command = `curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=${channel}`
  const version = channel === 'stable'
    ? releases.stableTag ?? text(language, 'brak wydania', 'not released')
    : releases.betaSha ? `beta · ${releases.betaSha.slice(0, 7)}` : (loaded ? text(language, 'brak obrazu beta', 'no beta image') : text(language, 'pobieranie…', 'loading…'))
  async function copyCommand() {
    if (!enabled) return
    await navigator.clipboard.writeText(command)
    setCopied(true)
    window.setTimeout(() => setCopied(false), 1800)
  }
  return <Card className={`install-command ${compact ? 'compact' : ''}`}><CardContent className="install-content">
    <div className="install-heading"><div><span className="install-label">{text(language, 'SZYBKA INSTALACJA', 'QUICK INSTALL')}</span><strong>{text(language, 'Uruchom Datilo w minutę', 'Run Datilo in a minute')}</strong></div>
      <div className="channel-select" role="group" aria-label={text(language, 'Kanał wydania', 'Release channel')}>
        <Button type="button" size="sm" variant={channel === 'beta' ? 'default' : 'outline'} onClick={() => setChannel('beta')} aria-pressed={channel === 'beta'}>Beta</Button>
        <Button type="button" size="sm" variant={channel === 'stable' ? 'default' : 'outline'} onClick={() => setChannel('stable')} aria-pressed={channel === 'stable'}>Stable</Button>
      </div>
    </div>
    <div className={`command-line ${!enabled ? 'disabled' : ''}`}><code><span>$</span> {enabled ? command : text(language, 'Kanał będzie dostępny po publikacji obrazu.', 'This channel will be available after an image is published.')}</code>
      <Button variant="ghost" size="icon" onClick={copyCommand} disabled={!enabled} aria-label={copied ? 'Copied' : text(language, 'Skopiuj polecenie', 'Copy command')}>{copied ? <Check /> : <Copy />}</Button>
    </div>
    <div className="install-meta"><span><i className={`status-dot ${enabled ? 'ready' : ''}`} />{channel === 'beta' ? text(language, 'Najnowszy build beta', 'Latest beta build') : text(language, 'Najnowsze wydanie stable', 'Latest stable release')}</span><Badge variant={enabled ? 'secondary' : 'outline'}>{version}</Badge>{channel === 'stable' && releases.stableUrl && <a href={releases.stableUrl} target="_blank" rel="noreferrer" aria-label="View stable release"><ExternalLink size={13}/></a>}</div>
    {!enabled && loaded && <p className="channel-note">{text(language, 'Brak stabilnego wydania. Wybierz Beta, aby zainstalować najnowszy build.', 'No stable release yet. Choose Beta to install the latest build.')}</p>}
    <p className="command-footnote">{text(language, 'Wymagany Docker Engine i Docker Compose v2. Skrypt pobiera właściwą konfigurację, uruchamia konektory i podaje lokalny adres konfiguracji.', 'Requires Docker Engine and Docker Compose v2. The script downloads the matching configuration, starts the connectors and prints your local setup URL.')}</p>
  </CardContent></Card>
}

function HomePage({ language, channel, setChannel, releases, loaded }: { language: Language; channel: Channel; setChannel: (channel: Channel) => void; releases: ReleaseInfo; loaded: boolean }) {
  const featureItems = [
    { icon: Server, title: text(language, 'Pełna kontrola', 'Full control'), description: text(language, 'Uruchom Datilo na własnym serwerze i przechowuj pliki tam, gdzie chcesz.', 'Run Datilo on your own server and keep files where you want them.') },
    { icon: LockKeyhole, title: text(language, 'Prywatność z założenia', 'Private by design'), description: text(language, 'Twoja instancja, Twoje konta i Twoje dane. Bez zewnętrznego profilu.', 'Your instance, accounts and data. No third-party account.') },
    { icon: Zap, title: text(language, 'Lekka konstrukcja', 'Lightweight'), description: text(language, 'Nowoczesna chmura plików, którą uruchomisz jako zestaw kontenerów Docker.', 'A modern file cloud that runs as a small set of Docker containers.') },
  ]
  return <main className="home-page">
    <section className="hero-section site-container" id="product">
      <div className="hero-copy"><h1>{language === 'pl' ? <>Twoje pliki.<br/>Twój serwer.<br/><em>Twoje zasady.</em></> : <>Your files.<br/>Your server.<br/><em>Your rules.</em></>}</h1>
        <p className="hero-lede">{text(language, 'Datilo to prywatna chmura plików, którą uruchamiasz u siebie. Bez uzależnienia od zewnętrznych usług i bez kompromisów w kontroli nad danymi.', 'Datilo is a private file cloud you run yourself. No dependency on hosted services and no compromises on control of your data.')}</p>
        <div className="hero-links"><Button className="hero-action-button" render={<a href="#/docs/quick-start"/>}>{text(language, 'Zacznij tutaj', 'Get started')}<ArrowRight /></Button><Button className="hero-action-button" render={<a href={repository} target="_blank" rel="noreferrer"/>} variant="outline"><GitBranch />{text(language, 'Zobacz repozytorium', 'View on GitHub')}<ExternalLink /></Button></div>
        <InstallCommand language={language} channel={channel} setChannel={setChannel} releases={releases} loaded={loaded}/>
      </div>
      <ProductPreview language={language}/>
    </section>
    <section className="trust-strip site-container"><Shield /><strong>{text(language, 'Twoje dane zostają u Ciebie.', 'Your data stays yours.')}</strong><span>{text(language, 'Samodzielny hosting. Brak telemetryki. Jawne zasady HTTPS.', 'Self-hosted. No telemetry. Clear HTTPS boundaries.')}</span></section>
    <section className="features-section site-container" aria-label={text(language, 'Cechy produktu', 'Product features')}>
      {featureItems.map(({ icon: Icon, title, description }, index) => <article className="feature-item" key={title}><span className="feature-index">0{index + 1}</span><Icon className="feature-icon"/><h2>{title}</h2><p>{description}</p></article>)}
    </section>
    <section className="how-section" id="how-it-works"><div className="site-container how-grid"><div className="section-intro"><span className="section-kicker">{text(language, 'PROSTY START', 'A SIMPLE START')}</span><h2>{text(language, 'Od serwera do własnej chmury.', 'From server to your own cloud.')}</h2><p>{text(language, 'Jeden skrypt przygotowuje środowisko, uruchamia kontenery i podaje adres do jednorazowej konfiguracji.', 'One script prepares the environment, starts the containers and prints the address for one-time setup.')}</p><a className="text-link" href="#/docs/quick-start">{text(language, 'Zobacz instrukcję instalacji', 'Read the installation guide')}<ArrowRight /></a></div>
        <ol className="setup-steps"><li><span>01</span><div><strong>{text(language, 'Uruchom instalator', 'Run the installer')}</strong><p>{text(language, 'Wybierz kanał stable albo beta. Docker zrobi resztę.', 'Choose stable or beta. Docker takes it from there.')}</p></div></li><li><span>02</span><div><strong>{text(language, 'Skonfiguruj dostęp', 'Configure secure access')}</strong><p>{text(language, 'Kreator LAN pozwala podłączyć Tailscale lub Cloudflare przed utworzeniem konta.', 'The LAN wizard can connect Tailscale or Cloudflare before you create your account.')}</p></div></li><li><span>03</span><div><strong>{text(language, 'Korzystaj przez HTTPS', 'Use it over HTTPS')}</strong><p>{text(language, 'Po utworzeniu administratora cała reszta aplikacji wymaga HTTPS.', 'After creating the admin, every other part of the app requires HTTPS.')}</p></div></li></ol>
      </div></section>
    <section className="docs-preview site-container"><div><span className="section-kicker">{text(language, 'DOKUMENTACJA', 'DOCUMENTATION')}</span><h2>{text(language, 'Wiesz, co uruchamiasz.', 'Know what you are running.')}</h2><p>{text(language, 'Krok po kroku: instalacja, HTTPS, integracje i bezpieczne aktualizacje.', 'Step by step: installation, HTTPS, connectors and safe updates.')}</p><Button render={<a href="#/docs/quick-start"/>} variant="outline">{text(language, 'Przejdź do dokumentacji', 'Explore the documentation')}<ArrowRight/></Button></div><div className="docs-links">{docs.slice(0, 5).map(({ id, icon: Icon, pl, en }) => <a href={`#/docs/${id}`} key={id}><Icon/><span>{text(language, pl, en)}</span><ChevronRight/></a>)}</div></section>
    <section className="final-cta site-container"><div><span className="section-kicker">{text(language, 'ZACZNIJ OD SWOJEJ SIECI', 'START ON YOUR OWN NETWORK')}</span><h2>{text(language, 'Twoja chmura. Twoje miejsce.', 'Your cloud. Your place.')}</h2></div><Button className="final-action-button" render={<a href="#/docs/quick-start"/>}>{text(language, 'Uruchom Datilo', 'Get Datilo')}<ArrowRight/></Button></section>
  </main>
}

function CodeBlock({ children, label }: { children: string; label?: string }) {
  return <div className="docs-code"><div className="code-label"><Terminal size={14}/>{label ?? 'Terminal'}</div><pre><code>{children}</code></pre></div>
}

function DocBody({ id, language }: { id: DocId; language: Language }) {
  const t = (pl: string, en: string) => text(language, pl, en)
  switch (id) {
    case 'quick-start': return <>
      <p className="docs-lead">{t('Datilo działa w Docker Compose. Instalator pobiera najnowszy obraz z wybranego kanału, uruchamia aplikację wraz z opcjonalnymi konektorami i wypisuje lokalny adres kreatora.', 'Datilo runs with Docker Compose. The installer downloads the newest image from the selected channel, starts the app with optional connectors and prints the local setup address.')}</p>
      <h2>{t('Wymagania', 'Requirements')}</h2><ul><li>{t('Docker Engine i Docker Compose v2.', 'Docker Engine and Docker Compose v2.')}</li><li>{t('Wolumeny Docker lub inna trwała przestrzeń na bazę, pliki i stan konektorów.', 'Docker volumes or other persistent storage for the database, files and connector state.')}</li><li>{t('Przeglądarka w tej samej zaufanej sieci lokalnej na czas pierwszego uruchomienia.', 'A browser on the same trusted local network for first-run setup.')}</li></ul>
      <h2>{t('Instalacja beta', 'Install beta')}</h2><p>{t('Beta to najnowszy build z gałęzi main. Jest publikowana po przejściu CI. Polecenie działa na Linuksie i macOS z Docker Compose v2:', 'Beta is the newest build from main. It is published after CI passes. This command works on Linux and macOS with Docker Compose v2:')}</p><CodeBlock>{'curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=beta'}</CodeBlock>
      <h2>{t('Instalacja stable', 'Install stable')}</h2><p>{t('Stable wskazuje najnowsze opublikowane wydanie GitHub Release. Jeśli projekt nie ma jeszcze wydania, skrypt wyświetli informację, aby skorzystać z beta.', 'Stable selects the newest published GitHub Release. If the project has no release yet, the installer tells you to use beta instead.')}</p><CodeBlock>{'curl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=stable'}</CodeBlock>
      <h2>{t('Co robi instalator', 'What the installer does')}</h2><ol><li>{t('Sprawdza curl, Docker i Docker Compose v2.', 'Checks for curl, Docker and Docker Compose v2.')}</li><li>{t('Wybiera ostatni udany obraz beta lub najnowszy tag wydania stable.', 'Selects the latest successful beta image or newest stable release tag.')}</li><li>{t('Pobiera odpowiedni plik compose.yaml i zapisuje wybór wersji w katalogu ./datilo.', 'Downloads the matching compose.yaml and stores the selected version in ./datilo.')}</li><li>{t('Pobiera obrazy, uruchamia Datilo, Tailscale i Cloudflare Tunnel oraz podaje adresy do kreatora.', 'Pulls the images, starts Datilo, Tailscale and Cloudflare Tunnel, and prints setup URLs.')}</li></ol><p>{t('Domyślny katalog instalacji to ./datilo. Możesz go zmienić przez DATILO_INSTALL_DIR=/ścieżka. Port HTTP można zmienić przez DATILO_HTTP_PORT=8081.', 'The default install directory is ./datilo. Change it with DATILO_INSTALL_DIR=/path. Change the HTTP port with DATILO_HTTP_PORT=8081.')}</p>
      <h2>{t('Pierwsze uruchomienie', 'First run')}</h2><p>{t('Otwórz adres LAN wydrukowany przez instalator. Kreator HTTP pozwala podłączyć Tailscale lub wkleić token Cloudflare i utworzyć pierwsze konto administratora. Po utworzeniu administratora HTTP zostaje zamknięte na stałe; dalsze logowanie wymaga HTTPS.', 'Open the LAN URL printed by the installer. The HTTP wizard can connect Tailscale or accept a Cloudflare token and create the first administrator. After that, HTTP setup closes permanently; all further sign-in requires HTTPS.')}</p>
    </>
    case 'security': return <>
      <p className="docs-lead">{t('Datilo ogranicza HTTP do jednorazowego kreatora pierwszego uruchomienia. Logowanie, pliki, ustawienia i normalne operacje konektorów wymagają HTTPS.', 'Datilo limits HTTP to the one-time first-run wizard. Login, files, settings and normal connector operations require HTTPS.')}</p>
      <h2>{t('HTTP tylko w czasie konfiguracji', 'HTTP only during setup')}</h2><p>{t('Przed utworzeniem pierwszego administratora, na zaufanej sieci LAN można otworzyć stronę kreatora, pobrać jego zasoby, skonfigurować Tailscale/Cloudflare i utworzyć administratora. Hasło oraz token tunelu nie są wtedy szyfrowane w sieci. Nie wystawiaj portu 8080 do Internetu i używaj odizolowanej sieci.', 'Before the first administrator exists, the setup page, its assets, Tailscale/Cloudflare setup and account creation are allowed on a trusted LAN. The password and tunnel token are not encrypted in transit. Never expose port 8080 to the Internet; use an isolated network.')}</p>
      <p>{t('Po utworzeniu konta każdy zwykły endpoint HTTP zwraca stronę „Wymagane bezpieczne połączenie”. Wyjątkiem jest wewnętrzny healthcheck kontenera. Nie da się ponownie otworzyć kreatora przez HTTP.', 'After account creation, normal HTTP endpoints return a “Secure connection required” page. The internal container health check is the only exception. HTTP cannot reopen the setup wizard.')}</p>
      <h2>{t('Wybierz HTTPS', 'Choose HTTPS')}</h2><ul><li><a href="#/docs/tailscale">Tailscale Serve</a>{t(' automatycznie udostępnia adres HTTPS w tailnecie.', ' provides an HTTPS address on your tailnet.')}</li><li><a href="#/docs/cloudflare">Cloudflare Tunnel</a>{t(' udostępnia skonfigurowany host przez HTTPS Cloudflare.', ' exposes your configured hostname through Cloudflare HTTPS.')}</li><li>{t('Możesz użyć zaufanego certyfikatu TLS i lokalnego adresu LAN. Szczegóły opisuje plik', 'You can use a trusted TLS certificate and LAN address. See')} <a href={`${rawBase}/main/docs/install.md`} target="_blank" rel="noreferrer">docs/install.md</a>.</li></ul>
      <h2>{t('Zaufane proxy', 'Trusted proxies')}</h2><p>{t('Nagłówek X-Forwarded-Proto jest akceptowany tylko od statycznych adresów konektorów w sieci Compose 172.30.40.0/24: 172.30.40.2 i 172.30.40.3. Nie dodawaj ogólnych ani publicznych adresów do DATILO_TRUSTED_PROXY_IPS.', 'The X-Forwarded-Proto header is accepted only from static connector addresses in the Compose 172.30.40.0/24 network: 172.30.40.2 and 172.30.40.3. Never trust arbitrary or public addresses in DATILO_TRUSTED_PROXY_IPS.')}</p>
    </>
    case 'tailscale': return <>
      <p className="docs-lead">{t('Tailscale daje prywatny dostęp do Datilo z urządzeń w Twoim tailnecie. HTTPS zapewnia Tailscale Serve.', 'Tailscale provides private access to Datilo from your tailnet devices. Tailscale Serve provides HTTPS.')}</p>
      <h2>{t('Konfiguracja z kreatora', 'Configure in the setup wizard')}</h2><ol><li>{t('Uruchom instalator beta albo stable. Automatycznie startuje profil remote-access.', 'Run the beta or stable installer. It starts the remote-access profile.')}</li><li>{t('Otwórz lokalny adres HTTP i wybierz „Zaloguj do Tailscale”.', 'Open the local HTTP URL and choose “Connect Tailscale”.')}</li><li>{t('Otwórz jednorazowy link logowania w przeglądarce i zatwierdź urządzenie w panelu Tailscale.', 'Open the one-time login URL and approve the device in the Tailscale admin console.')}</li><li>{t('Wróć do kreatora i włącz Tailscale Serve.', 'Return to the wizard and enable Tailscale Serve.')}</li><li>{t('Utwórz pierwszego administratora i korzystaj z wydrukowanej nazwy HTTPS w tailnecie.', 'Create the first administrator and use the HTTPS tailnet hostname.')}</li></ol>
      <h2>{t('Ręczna konfiguracja', 'Manual setup')}</h2><CodeBlock>{'docker compose --profile remote-access up -d\ndocker compose exec datilo /datilo tailscale setup'}</CodeBlock><p>{t('Po zalogowaniu uruchom ponownie polecenie, aby włączyć Serve. Włącz DNS i certyfikaty HTTPS w ustawieniach swojego tailnetu. Konfiguracja zapisuje stan w wolumenie tailscale_state.', 'After login, run the command again to enable Serve. Enable DNS and HTTPS certificates in your tailnet settings. State is stored in the tailscale_state volume.')}</p>
      <h2>{t('Model sieci', 'Network model')}</h2><p>{t('Konektor działa w userspace, bez host network, /dev/net/tun i dodatkowych capabilities. Datilo udostępnia tylko lokalny port LAN 8080; Serve przekazuje ruch do datilo:8080 wewnątrz sieci Compose. Przeglądarka łączy się z Datilo przez HTTPS.', 'The connector runs in userspace without host networking, /dev/net/tun or extra capabilities. Datilo exposes LAN port 8080; Serve proxies to datilo:8080 on the Compose network. Your browser reaches Datilo over HTTPS.')}</p>
    </>
    case 'cloudflare': return <>
      <p className="docs-lead">{t('Cloudflare Tunnel łączy istniejący tunel z Twoją instancją Datilo i udostępnia hostname z HTTPS. Nie wymaga otwierania portu przychodzącego na routerze.', 'Cloudflare Tunnel connects an existing tunnel to Datilo and exposes its hostname over HTTPS. No inbound router port is required.')}</p>
      <h2>{t('Utwórz lub wybierz tunel', 'Create or select a tunnel')}</h2><p>{t('W panelu Cloudflare utwórz zdalnie zarządzany tunel i skonfiguruj publiczny hostname. Jako usługę docelową ustaw', 'In Cloudflare, create a remotely managed tunnel and configure a public hostname. Set the service destination to')} <code>http://datilo:8080</code>. {t('Datilo nie tworzy rekordów DNS ani polityk Cloudflare Access.', 'Datilo does not create DNS records or Cloudflare Access policies.')}</p>
      <h2>{t('Podłącz tunel w kreatorze', 'Connect the tunnel in setup')}</h2><ol><li>{t('Otwórz lokalny adres HTTP w zaufanej, odizolowanej sieci LAN.', 'Open the local HTTP address on a trusted, isolated LAN.')}</li><li>{t('Wklej token zdalnie zarządzanego tunelu w panelu Cloudflare kreatora.', 'Paste the remotely managed tunnel token into the Cloudflare panel in setup.')}</li><li>{t('Utwórz administratora, a potem otwórz hostname przez HTTPS.', 'Create the administrator, then open the HTTPS hostname.')}</li></ol><p className="docs-callout"><Shield size={18}/>{t('Token tunelu jest przesyłany bez szyfrowania podczas pierwszego setupu HTTP. Użyj wyłącznie zaufanej sieci LAN. Po setupie zarządzanie tokenem wymaga HTTPS.', 'The tunnel token is unencrypted during first-run HTTP setup. Use only a trusted LAN. Managing the token after setup requires HTTPS.')}</p>
      <h2>{t('Konfiguracja z terminala', 'Terminal setup')}</h2><CodeBlock>{'docker compose --profile remote-access up -d\ndocker compose exec -it datilo /datilo cloudflare setup'}</CodeBlock><p>{t('Terminalowy prompt nie wyświetla wpisywanego tokenu. Token trafia do osobnego, ograniczonego wolumenu konektorów, a nie do bazy danych ani logów aplikacji.', 'The terminal prompt does not echo the token. It is saved in a separate restricted connector volume, never in the database or application logs.')}</p>
      <h2>{t('Token Tunnel a token Access', 'Tunnel token vs Access token')}</h2><p>{t('Datilo używa tokenu Tunnel wyłącznie do połączenia konektora cloudflared. Nie jest to token serwisowy Cloudflare Access. Jeśli włączysz Access, skonfiguruj polityki i uwierzytelnianie oddzielnie w Cloudflare.', 'Datilo uses a Tunnel token only to connect cloudflared. It is not a Cloudflare Access service token. If you enable Access, configure its policies and authentication separately in Cloudflare.')}</p>
    </>
    case 'operations': return <>
      <p className="docs-lead">{t('Baza, pliki użytkowników i stan konektorów mają osobne wolumeny. Kopiuj je jako jeden spójny zestaw, aby zachować poprawne powiązania.', 'The database, user files and connector state live in separate volumes. Back them up as a consistent set to preserve their relationships.')}</p>
      <h2>{t('Wolumeny', 'Volumes')}</h2><div className="docs-table"><div><strong>datilo_state</strong><span>{t('SQLite, sesje i ustawienia instancji', 'SQLite, sessions and instance settings')}</span></div><div><strong>datilo_data</strong><span>{t('Pliki użytkowników', 'User files')}</span></div><div><strong>datilo_connectors</strong><span>{t('Token Cloudflare i socket Tailscale', 'Cloudflare token and Tailscale socket')}</span></div><div><strong>tailscale_state</strong><span>{t('Tożsamość urządzenia w tailnecie', 'Tailnet device identity')}</span></div></div>
      <p>{t('Zwykłe docker compose down nie usuwa wolumenów. docker compose down -v usuwa je bezpowrotnie. Nie używaj -v przy aktualizacji.', 'docker compose down keeps volumes. docker compose down -v permanently deletes them. Never use -v when upgrading.')}</p>
      <h2>{t('Aktualizacja', 'Update')}</h2><p>{t('Instalator można uruchomić ponownie w tym samym katalogu. Zaktualizuje compose.yaml i .env do wybranego kanału, pobierze obraz i odtworzy kontenery bez usuwania wolumenów. Zrób kopię zapasową przed zmianą wersji.', 'Run the installer again in the same directory to update. It refreshes compose.yaml and .env for the selected channel, pulls the image and recreates containers without deleting volumes. Back up your data before changing versions.')}</p><CodeBlock>{'cd datilo\ncurl -fsSL https://wmatewski.github.io/datilo/install.sh | sh -s -- --channel=beta'}</CodeBlock>
      <h2>{t('Ograniczenia obecnej wersji', 'Current limitations')}</h2><ul><li>{t('Brak przetestowanej procedury skoordynowanego backupu i odtworzenia.', 'Coordinated backup and restore has not yet been tested.')}</li><li>{t('Brak gwarancji zgodności migracji bazy między wydaniami.', 'Database migration compatibility is not yet guaranteed.')}</li><li>{t('Przed użyciem do nieodtwarzalnych danych zapoznaj się z aktualnym statusem projektu.', 'Review the current project status before storing irreplaceable files.')}</li></ul>
    </>
    case 'troubleshooting': return <>
      <p className="docs-lead">{t('Najczęstsze problemy z instalacją, kreatorem setupu i dostępem HTTPS.', 'Common issues with installation, setup and HTTPS access.')}</p>
      <h2>{t('Adres HTTP pokazuje „Wymagane bezpieczne połączenie”', 'HTTP shows “Secure connection required”')}</h2><p>{t('Utworzono już administratora. To oczekiwane: HTTP działa tylko w pierwszym setupie i nie może go ponownie otworzyć. Uruchom Tailscale Serve, Cloudflare Tunnel albo zaufany certyfikat LAN i użyj adresu HTTPS.', 'An administrator already exists. This is expected: HTTP only works during first setup and cannot reopen it. Start Tailscale Serve, Cloudflare Tunnel or a trusted LAN certificate and use the HTTPS URL.')}</p>
      <h2>{t('Nie widać Tailscale/Cloudflare w kreatorze', 'Tailscale/Cloudflare is unavailable in setup')}</h2><p>{t('Sprawdź, czy instalator lub Compose uruchamia profil remote-access. Ręcznie: docker compose --profile remote-access up -d. Potem odśwież status konektorów.', 'Check whether the installer or Compose started the remote-access profile. Run docker compose --profile remote-access up -d manually, then refresh connector status.')}</p>
      <h2>{t('Docker nie może pobrać obrazu', 'Docker cannot pull the image')}</h2><p>{t('Obrazy są publikowane w GitHub Container Registry. Sprawdź dostęp do ghcr.io i status workflowów GitHub Actions. Kanał beta pojawia się po udanym buildzie gałęzi main; stable wymaga opublikowanego GitHub Release.', 'Images are published to GitHub Container Registry. Check access to ghcr.io and the GitHub Actions workflow status. Beta appears after a successful main build; stable requires a published GitHub Release.')}</p>
      <h2>{t('Tunnel nie łączy się z Datilo', 'Tunnel cannot reach Datilo')}</h2><p>{t('Upewnij się, że Cloudflare Tunnel jest zdalnie zarządzany, a public hostname kieruje do http://datilo:8080. Sprawdź, czy token jest zapisany i czy kontener cloudflared działa.', 'Make sure the Cloudflare Tunnel is remotely managed and the public hostname points to http://datilo:8080. Check that the token is configured and the cloudflared container is running.')}</p><CodeBlock>{'docker compose --profile remote-access ps\ndocker compose --profile remote-access logs --tail=100 datilo cloudflared tailscale'}</CodeBlock>
      <h2>{t('Tailscale nie pokazuje adresu HTTPS', 'Tailscale has no HTTPS address')}</h2><p>{t('Włącz HTTPS certificates i MagicDNS w ustawieniach DNS tailnetu. Sprawdź status urządzenia Tailscale i ponownie uruchom konfigurację Serve.', 'Enable HTTPS certificates and MagicDNS in your tailnet DNS settings. Check the Tailscale device status and configure Serve again.')}</p>
    </>
    case 'releases': return <>
      <p className="docs-lead">{t('Datilo rozróżnia ciągłe buildy beta i wersjonowane wydania stable. Żaden kanał samoczynnie nie aktualizuje uruchomionego serwera.', 'Datilo separates continuous beta builds from versioned stable releases. Neither channel automatically updates a running server.')}</p>
      <h2>Beta</h2><p>{t('Każdy push do main, który przejdzie workflow CI, publikuje obraz z tagiem beta oraz niezmienny tag beta-<commit SHA>. Instalator wybiera ostatni udany build i zapisuje pełny SHA w pliku .env.', 'Each push to main that passes CI publishes a beta tag and an immutable beta-<commit SHA> tag. The installer selects the latest successful build and writes its full SHA to .env.')}</p>
      <h2>Stable</h2><p>{t('Publikacja GitHub Release buduje wersjonowane obrazy, tag wX.Y.Z oraz alias stable. Instalator stable wybiera najnowsze opublikowane wydanie GitHub Release.', 'Publishing a GitHub Release builds versioned images, the vX.Y.Z tag and the stable alias. The stable installer selects the newest published GitHub Release.')}</p>
      <h2>{t('Ręczna aktualizacja', 'Manual update')}</h2><p>{t('Uruchom ponownie instalator w istniejącym katalogu instalacji albo wykonaj pull/up przy zachowaniu tego samego DATILO_IMAGE_TAG. Najpierw wykonaj backup wolumenów.', 'Rerun the installer in the existing install directory, or run pull/up with the same DATILO_IMAGE_TAG. Back up volumes first.')}</p><CodeBlock>{'docker compose --profile remote-access pull\ndocker compose --profile remote-access up -d'}</CodeBlock>
      <p>{t('Wydania stable i bieżące buildy beta są widoczne na', 'Stable releases and recent beta builds are listed on')} <a href={`${repository}/releases`} target="_blank" rel="noreferrer">GitHub Releases</a> {t('oraz w', 'and in')} <a href={`${repository}/actions`} target="_blank" rel="noreferrer">GitHub Actions</a>.</p>
    </>
    case 'architecture': return <>
      <p className="docs-lead">{t('Datilo składa się z jednego serwera aplikacji i opcjonalnych konektorów. Baza metadanych i zawartość plików są rozdzielone.', 'Datilo uses one application server and optional connectors. Metadata and file contents are stored separately.')}</p>
      <h2>{t('Komponenty', 'Components')}</h2><ul><li><strong>datilo</strong> — {t('serwer Go, interfejs React z oficjalnych komponentów shadcn/ui i SQLite.', 'Go server, React UI using official shadcn/ui components and SQLite.')}</li><li><strong>tailscale</strong> — {t('opcjonalny konektor userspace, osobny persistent state, HTTPS Serve.', 'optional userspace connector, persistent state and HTTPS Serve.')}</li><li><strong>cloudflared</strong> — {t('opcjonalny supervisor tunelu zarządzanego tokenem, poza katalogiem danych.', 'optional token-managed tunnel supervisor, isolated from the data directory.')}</li></ul>
      <h2>{t('Granice bezpieczeństwa', 'Security boundaries')}</h2><ul><li>{t('Pierwsze setup HTTP kończy się po utworzeniu administratora.', 'First-run HTTP ends after the administrator is created.')}</li><li>{t('Sesje to nieprzezroczyste tokeny serwerowe z ciasteczkiem Secure HttpOnly i ochroną CSRF.', 'Sessions use opaque server-side tokens with Secure HttpOnly cookies and CSRF protection.')}</li><li>{t('Każde konto ma osobny katalog systemu plików otwierany przez Go os.Root.', 'Each account has a separate filesystem root opened through Go os.Root.')}</li><li>{t('Obrazy aplikacji używają nieuprzywilejowanego użytkownika i read-only root filesystem.', 'Application images use an unprivileged user and read-only root filesystem.')}</li></ul>
      <p>{t('Dokładniejszy opis architektury i znane braki znajdziesz w', 'Read the complete architecture and known limitations in')} <a href={`${rawBase}/main/docs/architecture.md`} target="_blank" rel="noreferrer">docs/architecture.md</a> {t('oraz', 'and')} <a href={`${rawBase}/main/docs/implementation-status.md`} target="_blank" rel="noreferrer">docs/implementation-status.md</a>.</p>
    </>
  }
}

function DocsPage({ language, selected, setSelected }: { language: Language; selected: DocId; setSelected: (id: DocId) => void }) {
  const selectedIndex = docs.findIndex((doc) => doc.id === selected)
  const current = docs[selectedIndex]
  const previous = docs[selectedIndex - 1]
  const next = docs[selectedIndex + 1]
  function navigate(id: DocId) { setSelected(id); window.location.hash = `/docs/${id}`; window.scrollTo(0, 0) }
  return <main className="docs-page site-container"><div className="docs-breadcrumb"><a href="#/">Datilo</a><ChevronRight size={14}/><span>{text(language, 'Dokumentacja', 'Documentation')}</span></div>
    <div className="docs-layout"><aside className="docs-sidebar"><div className="sidebar-title"><BookOpen/><strong>{text(language, 'DOKUMENTACJA', 'DOCUMENTATION')}</strong></div><nav>{docs.map(({ id, icon: Icon, pl, en }) => <Button variant="ghost" key={id} onClick={() => navigate(id)} className={selected === id ? 'selected' : ''}><Icon size={16}/><span>{text(language, pl, en)}</span><ChevronRight size={14}/></Button>)}</nav><div className="sidebar-help"><p>{text(language, 'Potrzebujesz pomocy?', 'Need help?')}</p><a href={`${repository}/issues`} target="_blank" rel="noreferrer">{text(language, 'Zgłoś problem', 'Open an issue')}<ExternalLink size={13}/></a></div></aside>
      <article className="docs-article"><div className="article-topline"><span>{text(language, current.pl, current.en)}</span><a href={`${rawBase}/main/docs/install.md`} target="_blank" rel="noreferrer">{text(language, 'Edytuj na GitHubie', 'Edit on GitHub')}<ExternalLink size={13}/></a></div><h1>{text(language, current.pl, current.en)}</h1><DocBody id={selected} language={language}/><div className="article-pagination">{previous ? <button onClick={() => navigate(previous.id)}><ArrowLeft/><span><small>{text(language, 'POPRZEDNIA', 'PREVIOUS')}</small><strong>{text(language, previous.pl, previous.en)}</strong></span></button> : <span/>}{next && <button className="next" onClick={() => navigate(next.id)}><span><small>{text(language, 'NASTĘPNA', 'NEXT')}</small><strong>{text(language, next.pl, next.en)}</strong></span><ArrowRight/></button>}</div></article>
    </div></main>
}

function Footer({ language }: { language: Language }) {
  return <footer className="site-footer"><div className="site-container footer-inner"><Logo/><p>{text(language, 'Prywatna chmura plików. U Ciebie.', 'A private file cloud. At home.')}</p><div><a href="#/docs/quick-start">{text(language, 'Dokumentacja', 'Documentation')}</a><a href={repository} target="_blank" rel="noreferrer">GitHub</a><a href={`${repository}/blob/main/LICENSE`} target="_blank" rel="noreferrer">AGPL-3.0-or-later</a></div><span>© {new Date().getFullYear()} Datilo</span></div></footer>
}

export function SiteApp() {
  const [language, setLanguageState] = useState<Language>(detectLanguage)
  const [route, setRoute] = useState(readHash)
  const [channel, setChannel] = useState<Channel>('beta')
  const { theme, toggle: toggleTheme } = useTheme()
  const { releases, loaded } = useReleaseInfo()
  useEffect(() => {
    const sync = () => setRoute(readHash())
    window.addEventListener('hashchange', sync)
    return () => window.removeEventListener('hashchange', sync)
  }, [])
  useEffect(() => {
    const params = new URLSearchParams(window.location.search)
    const requested = params.get('channel')
    if (requested === 'beta' || requested === 'stable') setChannel(requested)
  }, [])
  const docMatch = useMemo(() => route.match(/^docs\/([a-z-]+)$/), [route])
  const selectedDoc = docs.find((doc) => doc.id === docMatch?.[1])?.id ?? 'quick-start'
  const isDocs = Boolean(docMatch)
  function setLanguage(language: Language) {
    setLanguageState(language)
    document.documentElement.lang = language
    localStorage.setItem('datilo-site-language', language)
  }
  return <div className="datilo-site"><Header language={language} setLanguage={setLanguage} theme={theme} toggleTheme={toggleTheme} isDocs={isDocs}/>
    {isDocs ? <DocsPage language={language} selected={selectedDoc} setSelected={(id) => { window.location.hash = `/docs/${id}`; setRoute(`docs/${id}`) }}/> : <HomePage language={language} channel={channel} setChannel={setChannel} releases={releases} loaded={loaded}/>}
    <Footer language={language}/>
  </div>
}
