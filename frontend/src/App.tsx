import { useEffect, useState } from 'react';
import KioskList from './KioskList';
import KioskDetail from './KioskDetail';
import AuthBoundary from './AuthBoundary';


function selectedID() {
  return window.location.hash.match(/^#kiosk\/([1-9]\d*)$/)?.[1] ?? null;
}

export default function App() {
  const [id, setID] = useState(selectedID);
  useEffect(() => {
    const onChange = () => setID(selectedID());
    window.addEventListener('hashchange', onChange);
    return () => window.removeEventListener('hashchange', onChange);
  }, []);

  return (
    <main>
      <header>
        <h1>KioskGO</h1>
        <p>Register och historik för kiosker.</p>
      </header>

      <AuthBoundary>{id ? <KioskDetail key={id} id={id} /> : <KioskList />}</AuthBoundary>
    </main>
  );
}
