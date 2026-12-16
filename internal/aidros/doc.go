// AJEAN — cœur du binaire (package aidros, appelé par cmd/aidros). Go n'autorise
// pas de sous-dossiers dans un même package : les fichiers sont donc préfixés
// par domaine.
//
//	run.go        point d'entrée : dispatch des sous-commandes, AjeanHome() et
//	              l'arborescence de données
//	store.go      LA base (bbolt) : configuration, préférences, conversation,
//	              clés, jetons, interrupteurs — tout l'état non éditable à la main
//	cli_*         expérience « application » (double-clic : UI + tray + splash)
//	web_*         serveur HTTP (port de l'interface : 8090 ici, 18090 sur le
//	              portable, les deux réglables — UI embarquée via go:embed ui/)
//	chat_*        chat CLI + conversation serveur partagée, compaction, mémoire,
//	              outils de l'agent (dont accès internet)
//	llm_*         client llama-server (complétions, endpoint OpenAI, bench, test)
//	engine_*      le moteur llama.cpp livré avec Aidros : version épinglée
//	              (LLAMA_CPP_VERSION + llama_cpp_assets.json), installation
//	              vérifiée, sonde des variantes, erreurs du journal
//	backend_*     GPU, serve (ExecStart), modèles et téléchargements, catalogue,
//	              presets, configuration
//	ui_service.go service de l'interface (unité systemd « ajean-ui », ou worker
//	              détaché sur macOS/Windows) : cmdUI, start/stop/status
//	sys_*         intégration OS : install, services, plateforme, process, tray,
//	              splash, tty, auto-update
//
// « Ajean Link » — l'accès distant via le relais ajean.link (tunnel sortant,
// chiffrement bout en bout, appairage, exposition publique OpenAI, sauvegarde
// sur le relais) — est SORTI du dépôt le 22/11/2026, sur l'ordre de l'humain :
// « elle n'a plus rien à faire dans notre code github ». Il reste une relique
// de notre côté, lisible dans l'histoire Git (branche link-relique, étiquette
// avant le retrait). Ne pas le redessiner depuis la mémoire : relire la
// branche.
//
// Les suffixes _windows/_linux/_darwin/_unix/_other portent les contraintes de
// compilation par OS.
//
// ⚠️ Les fichiers macOS ne se compilent qu'AVEC CGO (l'icône de barre de menus
// passe par Cocoa). Une compilation croisée depuis Windows ou Linux, comme les
// analyseurs lancés sans CGO, ne les voit PAS : un symbole qu'eux seuls
// utilisent passe pour du code mort, et le supprimer casse le build macOS sans
// aucun avertissement local. Seul le job « macos » de la CI le détecte. Avant de
// supprimer un symbole jugé inutilisé, vérifier `grep` sur les fichiers _darwin.
//
// DEUX SERVICES à l'exécution, un seul binaire :
//   - ajean-engine (« aidros serve ») exec llama-server ;
//   - ajean-ui (« aidros web ») sert l'UI locale, le tunnel du relais et
//     l'endpoint OpenAI depuis un SEUL process — condition d'une conversation
//     unique, celle-ci vivant en mémoire (voir chat_conversation.go).
//
// ui/index.html est GÉNÉRÉ depuis ui/src/ : éditer les sources puis
// `go generate ./internal/aidros` (voir tools/assemble-ui).
package aidros
