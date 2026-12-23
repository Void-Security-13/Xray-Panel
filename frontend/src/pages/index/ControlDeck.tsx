import type { ReactNode } from 'react';

import './ControlDeck.css';

export interface DeckAction {
  key: string;
  icon: ReactNode;
  label: string;
  onClick?: () => void;
  href?: string;
  tone?: 'danger' | 'highlight';
}

export interface DeckPanel {
  key: string;
  title: string;
  badge?: ReactNode;
  note?: string;
  actions: DeckAction[];
}

export default function ControlDeck({ panels }: { panels: DeckPanel[] }) {
  return (
    <div className="vs-deck">
      {panels.map((panel) => (
        <section key={panel.key} className="vs-panel">
          <header>
            <h3>{panel.title}</h3>
            {panel.badge}
          </header>
          {panel.note && <pre dir="ltr">{panel.note}</pre>}
          <div className="vs-actions">
            {panel.actions.map(({ key, icon, label, onClick, href, tone }) => {
              const content = (
                <>
                  <span className="vs-action-icon">{icon}</span>
                  <span>{label}</span>
                </>
              );
              const className = `vs-action ${tone ? `is-${tone}` : ''}`;
              return href ? (
                <a key={key} className={className} href={href} target="_blank" rel="noopener noreferrer">{content}</a>
              ) : (
                <button key={key} type="button" className={className} onClick={onClick}>{content}</button>
              );
            })}
          </div>
        </section>
      ))}
    </div>
  );
}
