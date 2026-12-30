import { useEffect, useState } from 'react';
import {
  Bike,
  Car,
  CheckCircle2,
  Compass,
  Download,
  MessageCircle,
  Receipt,
  Route,
  ShieldCheck,
  Smartphone,
} from 'lucide-react';

const API_URL = (
  import.meta.env.VITE_API_URL || 'https://nonhierarchical-nicky-verminous.ngrok-free.dev'
).replace(/\/+$/, '');

// Update these once you upload the built files or TestFlight link
const ANDROID_APK_URL = '/downloads/along-android.apk';
const IOS_INSTALL_URL = ''; // Put your TestFlight / App Store link here when published
const APP_VERSION = '1.0.0';

export default function App() {
  const [apiStatus, setApiStatus] = useState<'checking' | 'online' | 'offline'>('checking');

  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 5000);

    fetch(`${API_URL}/health`, {
      headers: { 'ngrok-skip-browser-warning': 'true' },
      signal: controller.signal,
    })
      .then(async (r) => {
        if (!r.ok) throw new Error('offline');
        const data = (await r.json()) as { status?: string };
        if (active) setApiStatus(data.status === 'ok' ? 'online' : 'offline');
      })
      .catch(() => {
        if (active) setApiStatus('offline');
      })
      .finally(() => clearTimeout(timer));

    return () => {
      active = false;
      clearTimeout(timer);
      controller.abort();
    };
  }, []);

  return (
    <div className="min-h-screen bg-[#F6F7F6] text-slate-900">
      {/* Minimal Header */}
      <header className="mx-auto flex max-w-4xl items-center justify-between px-5 py-5">
        <div className="flex items-center gap-2.5">
          <div className="flex h-9 w-9 items-center justify-center rounded-xl bg-brand text-white shadow-xs">
            <Compass className="h-5 w-5" />
          </div>
          <span className="text-lg font-bold tracking-tight">Along</span>
        </div>

        <span className="inline-flex items-center gap-2 rounded-full border border-slate-200 bg-white px-3 py-1.5 text-xs font-medium text-slate-600">
          <span
            className={`h-2 w-2 rounded-full ${
              apiStatus === 'online'
                ? 'bg-emerald-500'
                : apiStatus === 'checking'
                  ? 'bg-amber-400 animate-pulse'
                  : 'bg-rose-400'
            }`}
          />
          API {apiStatus === 'online' ? 'Online' : apiStatus === 'checking' ? 'Checking' : 'Offline'}
        </span>
      </header>

      {/* Hero Section */}
      <main className="mx-auto max-w-4xl px-5 pb-16 pt-8 sm:pt-14">
        <div className="text-center">
          <span className="inline-flex items-center gap-1.5 rounded-full bg-teal-50 px-3 py-1 text-xs font-medium text-brand">
            <Smartphone className="h-3.5 w-3.5" />
            Built with Flutter · Android &amp; iOS · v{APP_VERSION}
          </span>

          <h1 className="mx-auto mt-5 max-w-2xl text-3xl font-bold tracking-tight text-slate-900 sm:text-5xl">
            Travel your way.
            <br />
            Meet people going your way.
          </h1>

          <p className="mx-auto mt-4 max-w-xl text-sm leading-relaxed text-slate-600 sm:text-base">
            Share empty seats in your car or bike, match with travellers on overlapping routes, and
            split petrol, toll, and parking fairly.
          </p>

          {/* Download Buttons */}
          <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
            <a
              href={ANDROID_APK_URL}
              download="along-android.apk"
              className="btn-primary w-full px-6 py-3.5 text-sm sm:w-auto"
            >
              <Download className="h-4 w-4" />
              Download for Android (.apk)
            </a>

            {IOS_INSTALL_URL ? (
              <a
                href={IOS_INSTALL_URL}
                target="_blank"
                rel="noreferrer"
                className="btn-secondary w-full px-6 py-3.5 text-sm sm:w-auto"
              >
                <Download className="h-4 w-4" />
                Install on iPhone (TestFlight)
              </a>
            ) : (
              <a
                href="#ios-install"
                className="btn-secondary w-full px-6 py-3.5 text-sm sm:w-auto"
              >
                <Smartphone className="h-4 w-4" />
                How to install on iOS
              </a>
            )}
          </div>

          <p className="mt-3 text-xs text-slate-400">
            Free · No ads · App connects to{' '}
            <span className="font-mono text-slate-500">
              {API_URL.replace(/^https?:\/\//, '')}
            </span>
          </p>
        </div>

        {/* Highlights */}
        <section className="mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2">
          {[
            {
              icon: Route,
              title: 'Overlapping route matching',
              desc: 'Going Cherthala → Kochi? Match riders travelling from Alappuzha or stopping at Aroor automatically.',
            },
            {
              icon: Receipt,
              title: 'Exact expense sharing',
              desc: 'Split petrol, diesel, toll, and parking equally or by distance in exact paise, with cash & UPI confirmation.',
            },
            {
              icon: MessageCircle,
              title: 'Limited pre-acceptance chat',
              desc: 'Discuss pickup spots and timing before accepting a request — no endless spam or open DMs.',
            },
            {
              icon: ShieldCheck,
              title: 'Cars, bikes & safety first',
              desc: 'One account works as both host and passenger, with verification, reviews, block, and report built in.',
            },
          ].map(({ icon: Icon, title, desc }) => (
            <div key={title} className="card p-5">
              <div className="mb-3 inline-flex h-9 w-9 items-center justify-center rounded-xl bg-teal-50 text-brand">
                <Icon className="h-5 w-5" />
              </div>
              <h2 className="text-sm font-semibold text-slate-900">{title}</h2>
              <p className="mt-1.5 text-xs leading-relaxed text-slate-600">{desc}</p>
            </div>
          ))}
        </section>

        {/* Supported Vehicles Strip */}
        <div className="mt-6 flex flex-wrap items-center justify-center gap-6 rounded-2xl border border-slate-200/80 bg-white px-5 py-4 text-xs font-medium text-slate-600">
          <span className="inline-flex items-center gap-1.5">
            <Car className="h-4 w-4 text-brand" /> Cars (up to 8 seats)
          </span>
          <span className="inline-flex items-center gap-1.5">
            <Bike className="h-4 w-4 text-brand" /> Motorcycles &amp; Scooters (1 pillion)
          </span>
          <span className="inline-flex items-center gap-1.5">
            <CheckCircle2 className="h-4 w-4 text-brand" /> Equal &amp; distance expense splits
          </span>
        </div>

        {/* Simple Install Instructions */}
        <section id="ios-install" className="mt-10 grid grid-cols-1 gap-4 sm:grid-cols-2">
          <div className="card p-5">
            <h3 className="text-sm font-semibold text-slate-900">Install on Android</h3>
            <ol className="mt-3 space-y-2 text-xs text-slate-600 list-decimal list-inside">
              <li>Tap <strong>Download for Android (.apk)</strong> above.</li>
              <li>Open the downloaded <code className="rounded bg-slate-100 px-1">along-android.apk</code> file.</li>
              <li>If prompted, allow <strong>Install unknown apps</strong> for your browser.</li>
              <li>Launch <strong>Along</strong>, create an account, and start travelling.</li>
            </ol>
          </div>

          <div className="card p-5">
            <h3 className="text-sm font-semibold text-slate-900">Install on iOS (iPhone)</h3>
            <ol className="mt-3 space-y-2 text-xs text-slate-600 list-decimal list-inside">
              <li>Apple requires iOS apps to be installed via <strong>TestFlight</strong> or the <strong>App Store</strong>.</li>
              <li>Build the Flutter project in <code className="rounded bg-slate-100 px-1">travel-app/</code> using Xcode (macOS) or Codemagic/GitHub Actions.</li>
              <li>Upload to TestFlight and paste the invite link into <code className="rounded bg-slate-100 px-1">IOS_INSTALL_URL</code>.</li>
            </ol>
          </div>
        </section>
      </main>

      <footer className="border-t border-slate-200/80 bg-white/60 py-6 text-center text-xs text-slate-400">
        Along — Social Travel &amp; Ride Sharing
      </footer>
    </div>
  );
}
