import 'dart:async';

import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';

import '../api/api_client.dart';
import '../strings.dart';

/// Starts a file download; returns false if it could not be started.
typedef Downloader = Future<bool> Function(Uri uri);

/// Default downloader: the API answers with `Content-Disposition: attachment`, so opening the URL in the
/// same tab downloads the file and the page stays where it is. The visual HTML report without `download`
/// is shown, so it opens in a new tab (F14).
Future<bool> launchDownload(Uri uri) =>
    launchUrl(uri, webOnlyWindowName: isReportView(uri) ? '_blank' : '_self');

/// True for the HTML report URL that shows the report instead of downloading it.
bool isReportView(Uri uri) =>
    uri.path.endsWith('/report.html') &&
    !uri.queryParameters.containsKey('download');

/// Progress and report for one scan. Spec: F7 (score, severity, list), F10/F13/F14 (report and downloads),
/// F11 (link, 1 hour), N3 (disclaimer), ADR-6 (nothing is stored).
class ResultPage extends StatefulWidget {
  const ResultPage({
    super.key,
    required this.api,
    required this.scanId,
    this.pollInterval = const Duration(seconds: 2),
    this.onDownload = launchDownload,
  });

  final ApiClient api;
  final String scanId;
  final Duration pollInterval;
  final Downloader onDownload;

  @override
  State<ResultPage> createState() => _ResultPageState();
}

class _ResultPageState extends State<ResultPage> {
  ScanStatus? _status;
  ScanFindings? _findings;
  String? _error;
  Timer? _timer;

  @override
  void initState() {
    super.initState();
    _load();
  }

  @override
  void dispose() {
    _timer?.cancel();
    super.dispose();
  }

  Future<void> _load() async {
    try {
      final s = await widget.api.getScan(widget.scanId);
      ScanFindings? f;
      if (s.hasResults) {
        f = await widget.api.getFindings(widget.scanId);
      }
      if (!mounted) return;
      setState(() {
        _status = s;
        _findings = f ?? _findings;
        _error = null;
      });
      // AI-4c: the result is shown at once; keep polling while the AI hints are still being made
      if (s.isFinished && s.ai?.status != 'running') {
        _timer?.cancel();
      } else {
        _timer ??= Timer.periodic(widget.pollInterval, (_) => _load());
      }
    } on ApiException catch (e) {
      if (!mounted) return;
      // 404 is final; other errors (network) keep polling.
      setState(() => _error = e.titleDe);
      if (e.status == 404) {
        _timer?.cancel();
      } else {
        _timer ??= Timer.periodic(widget.pollInterval, (_) => _load());
      }
    }
  }

  /// Opens the visual report (view) or downloads the report as [ext]. The HTML file download needs
  /// `?download=1`, otherwise the server shows it (F14, specs/11-report.md).
  Future<void> _download(BuildContext context, String ext,
      {bool view = false}) async {
    final messenger = ScaffoldMessenger.of(context);
    var uri = widget.api.reportUri(widget.scanId, ext);
    if (ext == 'html' && !view) {
      uri = uri.replace(queryParameters: const {'download': '1'});
    }
    final ok = await widget.onDownload(uri);
    if (!ok) {
      messenger.showSnackBar(const SnackBar(
          content: Text('Der Download konnte nicht gestartet werden.')));
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(
        title: const Text('Prüfergebnis'),
        actions: [
          TextButton(
              onPressed: () => context.go('/'),
              child: const Text('Neue Prüfung')),
        ],
      ),
      body: Center(
        child: ConstrainedBox(
          constraints: const BoxConstraints(maxWidth: 720),
          child: ListView(
              padding: const EdgeInsets.all(24), children: _content(context)),
        ),
      ),
    );
  }

  List<Widget> _content(BuildContext context) {
    final theme = Theme.of(context);
    final s = _status;

    if (s == null) {
      if (_error != null) {
        return [
          Text(_error!, style: TextStyle(color: theme.colorScheme.error))
        ];
      }
      return const [Center(child: CircularProgressIndicator())];
    }

    if (s.status == 'blocked') {
      // C-6a, C-6e, C-BOT: the site does not allow a check; no results, never a guess
      return [
        Text('Diese Seite konnte nicht geprüft werden.',
            style: theme.textTheme.titleLarge),
        const SizedBox(height: 8),
        Text(s.errorDe ?? 'Die Seite lässt keine automatische Prüfung zu.'),
        const SizedBox(height: 24),
        Text(s.disclaimerDe ?? disclaimerDe, style: theme.textTheme.bodySmall),
      ];
    }

    if (s.status == 'failed') {
      return [
        Text('Die Prüfung ist fehlgeschlagen.',
            style: theme.textTheme.titleLarge),
        const SizedBox(height: 8),
        Text(s.errorDe ?? 'Unbekannter Fehler.'),
        const SizedBox(height: 24),
        Text(s.disclaimerDe ?? disclaimerDe, style: theme.textTheme.bodySmall),
      ];
    }

    if (!s.hasResults) {
      final waiting = s.status == 'queued';
      return [
        Text(
            waiting
                ? 'Ihre Prüfung wartet in der Schlange …'
                : 'Ihr Shop wird geprüft …',
            style: theme.textTheme.titleLarge),
        const SizedBox(height: 16),
        Semantics(
          label: 'Fortschritt der Prüfung',
          child: LinearProgressIndicator(
              value: s.pagesTotal > 0 ? s.pagesDone / s.pagesTotal : null),
        ),
        if (s.pagesTotal > 0) ...[
          const SizedBox(height: 8),
          Text('${s.pagesDone} von ${s.pagesTotal} Seiten geprüft'),
        ],
      ];
    }

    final f = _findings;
    return [
      _ScoreCard(status: s),
      const SizedBox(height: 8),
      if (s.status == 'incomplete')
        const Text(
            'Die Prüfung wurde wegen des Zeitlimits nicht vollständig durchgeführt.'),
      if (s.shopSystem != null && s.shopSystem!.isNotEmpty)
        Text('Shopsystem: ${s.shopSystem} (automatisch erkannt)'),
      if (s.notesDe.isNotEmpty) ...[
        const SizedBox(height: 8),
        Text('Hinweise zur Prüfung', style: theme.textTheme.titleMedium),
        for (final n in s.notesDe)
          Padding(
            padding: const EdgeInsets.only(top: 4),
            child: Text('• $n'),
          ),
      ],
      const SizedBox(height: 8),
      _DownloadCard(
        status: s,
        onDownload: (ext) => _download(context, ext),
        onView: () => _download(context, 'html', view: true),
      ),
      const SizedBox(height: 24),
      if (f != null) ...[
        if (f.ruleResults.any((r) => r.ruleId == 'A5'))
          Padding(
            padding: const EdgeInsets.only(bottom: 16),
            child: Text(keyboardLineDe(s.keyboardAllPages,
                s.keyboardPagesProbed, s.keyboardMaxPresses)),
          ),
        Text('Prüfregeln', style: theme.textTheme.titleLarge),
        const SizedBox(height: 8),
        if (f.ruleResults.isEmpty)
          const Text(
              'Für die gewählten Bereiche wurden noch keine Regeln ausgeführt.'),
        for (final r in f.ruleResults.where((r) => r.state != 'info'))
          _RuleTile(result: r),
        // S-5: information checks in their own block, not scored
        for (final r in f.ruleResults.where((r) => r.state == 'info'))
          _InfoBlock(result: r),
        const SizedBox(height: 24),
        Text(_problemsTitle(f.findings), style: theme.textTheme.titleLarge),
        const SizedBox(height: 8),
        if (f.findings.isEmpty)
          const Text('Es wurden keine Probleme gefunden.'),
        // RP-14: the same element on several pages is one tile
        for (final x
            in f.findings.where((x) => x.group == null || x.group == x.id))
          _FindingTile(
              finding: x,
              scanId: widget.scanId,
              pages: x.group == null
                  ? 1
                  : f.findings.where((y) => y.group == x.group).length),
      ],
      if (s.ai != null) AiBlock(report: s.ai!), // AI-3b: below the results
      const SizedBox(height: 32),
      Text(s.disclaimerDe ?? disclaimerDe, style: theme.textTheme.bodySmall),
    ];
  }
}

/// An information check (S-5, I1): summary, table and copyable examples. Never part of the score.
class _InfoBlock extends StatelessWidget {
  const _InfoBlock({required this.result});

  final RuleResult result;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final info = result.info;
    return Padding(
      padding: const EdgeInsets.only(top: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('Hinweise (keine Pflicht)', style: theme.textTheme.titleLarge),
          const SizedBox(height: 8),
          Text('${result.ruleId} ${ruleNameDe(result.ruleId)}',
              style: theme.textTheme.titleMedium),
          if (result.noteDe != null) ...[
            const SizedBox(height: 4),
            Text(result.noteDe!,
                style: const TextStyle(fontWeight: FontWeight.bold)),
          ],
          if (info != null) ...[
            for (final row in info.rows)
              Padding(
                padding: const EdgeInsets.only(top: 6),
                child: Column(
                  crossAxisAlignment: CrossAxisAlignment.start,
                  children: [
                    Text('${row.labelDe}: ${row.valueDe}'),
                    if (row.quoteDe != null && row.quoteDe!.isNotEmpty)
                      Padding(
                        padding: const EdgeInsets.only(left: 12, top: 2),
                        child: SelectableText(row.quoteDe!,
                            style: const TextStyle(fontFamily: 'monospace')),
                      ),
                  ],
                ),
              ),
            for (final c in info.codes) _InfoCodeCard(code: c),
          ],
        ],
      ),
    );
  }
}

class _InfoCodeCard extends StatelessWidget {
  const _InfoCodeCard({required this.code});

  final InfoCode code;

  @override
  Widget build(BuildContext context) {
    return Card(
      margin: const EdgeInsets.only(top: 12),
      child: Padding(
        padding: const EdgeInsets.all(12),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(code.titleDe, style: Theme.of(context).textTheme.titleSmall),
            const SizedBox(height: 6),
            SelectableText(code.code,
                style: const TextStyle(fontFamily: 'monospace')),
            if (code.noteDe != null) ...[
              const SizedBox(height: 6),
              Text(code.noteDe!),
            ],
            const SizedBox(height: 6),
            OutlinedButton.icon(
              onPressed: () async {
                await Clipboard.setData(ClipboardData(text: code.code));
                if (context.mounted) {
                  ScaffoldMessenger.of(context).showSnackBar(
                      const SnackBar(content: Text('Beispiel kopiert.')));
                }
              },
              icon: const Icon(Icons.copy),
              label: const Text('Beispiel kopieren'),
            ),
          ],
        ),
      ),
    );
  }
}

/// Tells the user that nothing is stored and offers the report and downloads (ADR-6, F10, F13, F14, F11).
class _DownloadCard extends StatelessWidget {
  const _DownloadCard(
      {required this.status, required this.onDownload, required this.onView});

  final ScanStatus status;
  final void Function(String ext) onDownload;
  final VoidCallback onView;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final until = status.expiresAt == null
        ? 'eine Stunde lang'
        : 'bis ${formatTimeDe(status.expiresAt!)} Uhr';
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text('Bericht ansehen und herunterladen',
                style: theme.textTheme.titleMedium),
            const SizedBox(height: 8),
            Text(
              'Dieses Ergebnis wird nicht gespeichert. Es ist nur $until über '
              'diesen Link abrufbar und wird danach gelöscht. Laden Sie den '
              'Bericht herunter, um ihn zu behalten. Im Bericht sind die '
              'Fundstellen in Screenshots der Seiten markiert.',
            ),
            const SizedBox(height: 12),
            Wrap(
              spacing: 12,
              runSpacing: 8,
              children: [
                FilledButton.icon(
                  onPressed: onView,
                  icon: const Icon(Icons.open_in_new),
                  label: const Text('Bericht ansehen'),
                ),
                OutlinedButton.icon(
                  onPressed: () => onDownload('pdf'),
                  icon: const Icon(Icons.picture_as_pdf_outlined),
                  label: const Text('Bericht als PDF'),
                ),
                OutlinedButton.icon(
                  onPressed: () => onDownload('html'),
                  icon: const Icon(Icons.code),
                  label: const Text('Bericht als HTML'),
                ),
                OutlinedButton.icon(
                  onPressed: () => onDownload('json'),
                  icon: const Icon(Icons.data_object),
                  label: const Text('Daten als JSON'),
                ),
                TextButton.icon(
                  onPressed: () async {
                    final messenger = ScaffoldMessenger.of(context);
                    await Clipboard.setData(
                        ClipboardData(text: Uri.base.toString()));
                    messenger.showSnackBar(
                        const SnackBar(content: Text('Link kopiert.')));
                  },
                  icon: const Icon(Icons.link),
                  label: const Text('Link kopieren'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

class _ScoreCard extends StatelessWidget {
  const _ScoreCard({required this.status});

  final ScanStatus status;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final score = status.score;
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Semantics(
          container: true,
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Text('Anteil bestandener automatischer Prüfungen',
                  style: theme.textTheme.titleMedium),
              const SizedBox(height: 8),
              Text(score == null ? 'nicht berechenbar' : '$score %',
                  style: theme.textTheme.displaySmall),
              const SizedBox(height: 4),
              const Text(
                  'Das ist keine Aussage über vollständige Konformität.'),
            ],
          ),
        ),
      ),
    );
  }
}

class _RuleTile extends StatelessWidget {
  const _RuleTile({required this.result});

  final RuleResult result;

  @override
  Widget build(BuildContext context) {
    final (icon, color) = switch (result.state) {
      'passed' => (Icons.check_circle_outline, Colors.green.shade800),
      'failed' => (Icons.error_outline, Theme.of(context).colorScheme.error),
      _ => (Icons.help_outline, Theme.of(context).colorScheme.onSurfaceVariant),
    };
    final label = stateLabelDe(result.state);
    return ListTile(
      contentPadding: EdgeInsets.zero,
      leading: Icon(icon, color: color, semanticLabel: label),
      title: Text('${result.ruleId} · ${ruleNameDe(result.ruleId)}'),
      subtitle: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            result.state == 'failed' && result.pagesAffected > 0
                ? '$label · ${result.pagesAffected} Seite(n) betroffen'
                : label,
          ),
          if (result.noteDe != null && result.noteDe!.isNotEmpty)
            Text(result.noteDe!), // A5-7
        ],
      ),
    );
  }
}

/// "Gefundene Probleme (n)", or "(Elemente, Fundstellen)" when RP-14 groups exist.
String _problemsTitle(List<Finding> fs) {
  final elements = fs.where((x) => x.group == null || x.group == x.id).length;
  return elements == fs.length
      ? 'Gefundene Probleme (${fs.length})'
      : 'Gefundene Probleme ($elements Elemente, ${fs.length} Fundstellen)';
}

class _FindingTile extends StatelessWidget {
  const _FindingTile(
      {required this.finding, required this.scanId, this.pages = 1});

  final Finding finding;
  final String scanId;
  final int pages; // RP-14

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Card(
      child: ListTile(
        onTap: () => context.go('/r/$scanId/f/${finding.id}'), // F8 detail page
        trailing: const Icon(Icons.chevron_right),
        title: Text(
            '${severityLabelDe(finding.severity)} · ${finding.ruleId} ${ruleNameDe(finding.ruleId)}'),
        subtitle: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(finding.summaryDe),
            if (finding.url.isNotEmpty)
              Text(finding.url, style: theme.textTheme.bodySmall),
            if (pages > 1)
              Text('Gleiches Element auf $pages Seiten',
                  style: theme.textTheme.bodySmall),
          ],
        ),
      ),
    );
  }
}

/// The block "KI-Hinweise" (specs/13-ai-assistant.md AI-3b, AI-3c): per check what was checked, the hints that do
/// not fit ("passt" is only counted), each with its quote.
class AiBlock extends StatelessWidget {
  const AiBlock({super.key, required this.report});

  final AiReport report;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.only(top: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text('KI-Hinweise', style: theme.textTheme.titleLarge),
          const SizedBox(height: 8),
          Text(report.disclaimerDe,
              style: const TextStyle(fontWeight: FontWeight.bold)),
          const Text(
              'Die KI ändert keine Ergebnisse und nicht die Punktzahl.'),
          if (report.status == 'running') ...[
            const SizedBox(height: 8),
            const LinearProgressIndicator(),
          ],
          if (report.noteDe != null && report.noteDe!.isNotEmpty) ...[
            const SizedBox(height: 4),
            Text(report.noteDe!),
          ] else if (report.status == 'error') ...[
            const SizedBox(height: 4),
            const Text(
                'Die KI-Auswertung ist fehlgeschlagen. Die Prüfergebnisse oben sind davon nicht betroffen.'),
          ],
          for (final c in report.checks) ..._check(context, c),
        ],
      ),
    );
  }

  List<Widget> _check(BuildContext context, AiCheck c) {
    final theme = Theme.of(context);
    final hints = report.hints.where((h) => h.check == c.check).toList();
    final ok = hints.where((h) => h.verdict == 'ok').length;
    final line = [
      if (c.linesDe.isNotEmpty) c.linesDe,
      if (ok > 0) '$ok passen',
    ].join(' · ');
    final shown = hints.where((h) => h.verdict != 'ok');
    if (line.isEmpty && shown.isEmpty) return const [];
    return [
      const SizedBox(height: 12),
      Text(c.checkNameDe, style: theme.textTheme.titleMedium),
      if (line.isNotEmpty) Text(line, style: theme.textTheme.bodySmall),
      for (final h in shown)
        Card(
          child: Padding(
            padding: const EdgeInsets.all(12),
            child: Column(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Text(
                    h.text == null || h.text!.isEmpty
                        ? h.verdictDe
                        : '${h.verdictDe}: „${h.text}“',
                    style: const TextStyle(fontWeight: FontWeight.bold)),
                const SizedBox(height: 4),
                Text(h.reasonDe),
                if (h.missingDe.isNotEmpty)
                  Text('Fehlt: ${h.missingDe.join(', ')}'),
                if (h.suggestionDe != null && h.suggestionDe!.isNotEmpty)
                  SelectableText('Vorschlag: „${h.suggestionDe}“'),
                const SizedBox(height: 4),
                Text('Zitat: „${h.quote}“ · ${h.url}',
                    style: theme.textTheme.bodySmall),
              ],
            ),
          ),
        ),
    ];
  }
}
