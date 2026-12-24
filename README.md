# MediaHub

Un dashboard et des résumés Discord pour suivre Radarr, Sonarr, Seerr et Tautulli : demandes à valider ou en retard, ajouts, médias jamais lancés, espace disque.

## Démarrer

```sh
cp .env.example .env   # puis remplir le mot de passe et les clés API
docker compose up -d --build
```

Le dashboard est sur http://localhost:8787. `compose.yaml` force la simulation : approuver, refuser ou chercher est consigné dans le journal, sans rien transmettre aux applications.

## Résumés Discord

Matin et soir : nouvelles demandes et ajouts. Dimanche soir : en plus, demandes en retard et médias endormis, sans répéter un élément avant 30 jours. Rien à dire, aucun message. Dès que `DISCORD_WEBHOOK_URL` est rempli, les résumés partent vraiment, même en simulation.

## Limites connues

- Tautulli ne connaît que les lectures faites depuis son installation. MediaHub lui demande une fois par jour de relire l'inventaire de Plex, même en simulation : seul le cache de Tautulli change.
- Les demandes 4K ne sont pas distinguées des autres.
- Le dashboard est en HTTP, prévu pour le réseau local ou WireGuard. Ne pas l'exposer sur Internet.
