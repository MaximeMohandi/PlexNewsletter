# MediaHub : instructions d'agent

Finalité : `README.md`. Langage : `GLOSSARY.md`, à employer tel quel. Régime : production.

- Serveur Go, bibliothèque standard seulement. État dans un fichier JSON (`store.go`). Interface Svelte dans `web/`, embarquée dans le binaire.
- **Toute écriture vers une application passe par `Client.write` (`sources.go`)**, seul endroit où la simulation est appliquée. Ne jamais la contourner.
- Le Ménage est un inventaire. Ajouter une suppression est une décision de l'Imperator.
- Les clés API ne doivent apparaître ni dans une erreur, ni dans un journal, ni dans une réponse HTTP.
- Dépôt public : aucun secret, aucune donnée réelle dans les tests.

Commandes :

```sh
go vet ./... && go test ./...
(cd web && npm ci && npm run build)   # avant `go build`, pour embarquer l'interface
go run ./cmd/fake                     # faux services sur 127.0.0.1:8788, clé cle-de-test
docker compose up -d --build
```
