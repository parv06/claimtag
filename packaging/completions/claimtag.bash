# bash completion for claimtag. Made by 'claimtag completion bash'.
_claimtag() {
    local cur=${COMP_WORDS[COMP_CWORD]} subs= flags=
    COMPREPLY=()
    if [ "$COMP_CWORD" -eq 1 ]; then
        COMPREPLY=($(compgen -W "add agents bind browser clipboard completion doctor filter hook ignore import init list lock log lsp mask-file mcp passphrase precommit protect recover remove reveal run scan service status tpm unlock unprotect version help" -- "$cur"))
        return
    fi
    case "${COMP_WORDS[1]}" in
        add) subs="" flags="--shape" ;;
        agents) subs="install remove" flags="--settings --project --user --system --yes" ;;
        bind) subs="" flags="--alias --host --scheme --path --header --header-scheme --allow-private --database --user --tls --methods --passphrase-fd --clear --help" ;;
        browser) subs="install" flags="--extension-id --browser --dir --yes" ;;
        clipboard) subs="watch copy install uninstall status" flags="--primary --seconds --yes --passphrase-fd" ;;
        completion) subs="bash zsh" flags="" ;;
        doctor) subs="" flags="--project --json" ;;
        filter) subs="" flags="--shape --request --agent" ;;
        hook) subs="" flags="--agent --event --strict" ;;
        ignore) subs="sync" flags="--project --yes" ;;
        import) subs="" flags="--all --name --prefix --shape --yes" ;;
        init) subs="" flags="--tpm --no-recovery-key --passphrase-fd --allow-pipe" ;;
        list) subs="" flags="--json" ;;
        log) subs="" flags="-n --json" ;;
        lsp) subs="" flags="--mask-on-save --stdio" ;;
        mask-file) subs="" flags="--shape --check --whole-blocks" ;;
        passphrase) subs="" flags="--passphrase-fd --new-passphrase-fd --allow-pipe" ;;
        precommit) subs="install uninstall status" flags="--project --hooks --require-vault --yes" ;;
        recover) subs="" flags="--passphrase-fd --recovery-key-fd --passphrase-only --no-recovery-key --allow-pipe" ;;
        reveal) subs="" flags="--passphrase-fd --allow-pipe" ;;
        run) subs="" flags="--gate --isolated --mask --image --writable-git --show --broker-socket" ;;
        scan) subs="" flags="--project --staged --changed --commits --ai-tools --message --pushed --received --hg-commit --svn-commit --tortoise-svn --strict --possible --personal --json --sarif --exclude --require-vault --help" ;;
        service) subs="install uninstall status" flags="--broker --gate --gate-keys --gate-web --yes" ;;
        status) subs="" flags="--gates --json" ;;
        tpm) subs="status bind unbind" flags="--json --passphrase-fd --no-recovery-key --allow-pipe" ;;
        unlock) subs="" flags="--passphrase-fd" ;;
    esac
    case "$cur" in
        -*) COMPREPLY=($(compgen -W "$flags" -- "$cur")) ;;
        *) if [ "$COMP_CWORD" -eq 2 ] && [ -n "$subs" ]; then COMPREPLY=($(compgen -W "$subs" -- "$cur")); fi ;;
    esac
}
complete -o default -F _claimtag claimtag
