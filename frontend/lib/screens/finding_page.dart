import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:go_router/go_router.dart';

import '../api/api_client.dart';
import '../fix_template.dart';
import '../strings.dart';

/// Finding detail (F8): explanation, location, crop and the copyable fix.
class FindingPage extends StatefulWidget {
  const FindingPage(
      {super.key,
      required this.api,
      required this.scanId,
      required this.findingId});

  final ApiClient api;
  final String scanId;
  final String findingId;

  @override
  State<FindingPage> createState() => _FindingPageState();
}

class _FindingPageState extends State<FindingPage> {
  Finding? _finding;
  String? _error;
  bool _loading = true;

  @override
  void initState() {
    super.initState();
    _load();
  }

  Future<void> _load() async {
    try {
      final f = await widget.api.getFindings(widget.scanId);
      if (!mounted) return;
      final hit = f.findings.where((x) => x.id == widget.findingId);
      setState(() {
        _finding = hit.isEmpty ? null : hit.first;
        _error = hit.isEmpty ? 'Diese Fundstelle gibt es nicht.' : null;
        _loading = false;
      });
    } on ApiException catch (e) {
      if (!mounted) return;
      setState(() {
        _error = e.titleDe;
        _loading = false;
      });
    }
  }

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Fundstelle')),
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
    final back = Align(
      alignment: Alignment.centerLeft,
      child: TextButton.icon(
        onPressed: () => context.go('/r/${widget.scanId}'),
        icon: const Icon(Icons.arrow_back),
        label: const Text('Zurück zum Ergebnis'),
      ),
    );
    if (_loading) {
      return [back, const Center(child: CircularProgressIndicator())];
    }
    final f = _finding;
    if (f == null) {
      return [
        back,
        Text(_error ?? 'Diese Fundstelle gibt es nicht.',
            style: TextStyle(color: theme.colorScheme.error)),
      ];
    }
    const mono = TextStyle(fontFamily: 'monospace');
    return [
      back,
      const SizedBox(height: 8),
      Text(
          '${severityLabelDe(f.severity)} · ${f.ruleId} ${ruleNameDe(f.ruleId)}',
          style: theme.textTheme.titleLarge),
      const SizedBox(height: 8),
      if (f.summaryDe.isNotEmpty) Text(f.summaryDe),
      if (f.explanationDe.isNotEmpty) ...[
        const SizedBox(height: 8),
        Text(f.explanationDe),
      ],
      const SizedBox(height: 16),
      Text('Seite', style: theme.textTheme.labelLarge),
      SelectableText(f.url),
      if (f.selector.isNotEmpty) ...[
        const SizedBox(height: 8),
        Text('Element', style: theme.textTheme.labelLarge),
        SelectableText(f.selector, style: mono),
      ],
      if (f.snippet.isNotEmpty) ...[
        const SizedBox(height: 4),
        SelectableText(f.snippet, style: mono),
      ],
      if (f.hasCrop && f.hasAfterCrop) ...[
        const SizedBox(height: 16),
        _BeforeAfterImages(
          before: widget.api.cropUri(widget.scanId, f.id),
          after: widget.api.afterUri(widget.scanId, f.id),
        ),
      ] else if (f.hasCrop) ...[
        const SizedBox(height: 16),
        Image.network(
          widget.api.cropUri(widget.scanId, f.id).toString(),
          semanticLabel: 'Ausschnitt der Seite mit der Fundstelle',
          errorBuilder: (_, __, ___) => const SizedBox.shrink(),
        ),
      ],
      if (f.fix != null) ...[
        const SizedBox(height: 24),
        _FixCard(fix: f.fix!, before: f.snippet),
      ],
    ];
  }
}

/// Before/after crops side by side, stacked on narrow screens (FX-1c). The "after" image shows the default
/// suggestion only (FX-2d).
class _BeforeAfterImages extends StatelessWidget {
  const _BeforeAfterImages({required this.before, required this.after});

  final Uri before, after;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    Widget one(String label, Uri uri, String semantic) => Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Text(label, style: theme.textTheme.labelLarge),
            const SizedBox(height: 4),
            Image.network(uri.toString(),
                semanticLabel: semantic,
                errorBuilder: (_, __, ___) => const SizedBox.shrink()),
          ],
        );
    final b = one('Vorher', before, 'Ausschnitt der Seite mit der Fundstelle');
    final a = one('Nachher (Vorschau mit dem Standardvorschlag)', after,
        'Derselbe Ausschnitt mit dem Vorschlag');
    return LayoutBuilder(builder: (context, c) {
      if (c.maxWidth < 520) {
        return Column(children: [b, const SizedBox(height: 12), a]);
      }
      return Row(crossAxisAlignment: CrossAxisAlignment.start, children: [
        Expanded(child: b),
        const SizedBox(width: 12),
        Expanded(child: a),
      ]);
    });
  }
}

/// The fix with adjustable parameters (FX-2). Values are filled in the browser; nothing is sent to the server
/// and nothing is stored (FX-2b, FX-2e).
class _FixCard extends StatefulWidget {
  const _FixCard({required this.fix, required this.before});

  final FindingFix fix;
  final String before;

  @override
  State<_FixCard> createState() => _FixCardState();
}

class _FixCardState extends State<_FixCard> {
  final Map<String, String> _values = {};
  final Map<String, TextEditingController> _controllers = {};

  FixTemplate? get _tpl => widget.fix.template;

  @override
  void initState() {
    super.initState();
    for (final p in _tpl?.params ?? const <FixParam>[]) {
      _values[p.name] = p.value;
      if (p.kind != 'select') {
        _controllers[p.name] = TextEditingController(text: p.value);
      }
    }
  }

  @override
  void dispose() {
    for (final c in _controllers.values) {
      c.dispose();
    }
    super.dispose();
  }

  bool get _changed =>
      _tpl != null && _tpl!.params.any((p) => _values[p.name] != p.value);

  void _reset() {
    setState(() {
      for (final p in _tpl!.params) {
        _values[p.name] = p.value;
        _controllers[p.name]?.text = p.value;
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final fix = widget.fix;
    final tpl = _tpl;
    var text = fix.textDe, code = fix.code ?? '', after = fix.after ?? '';
    if (tpl != null) {
      final vals = tpl.valuesFor(_values);
      text = fillTemplate(tpl.textDe, vals);
      code = fillTemplate(tpl.code, vals);
      after = tpl.after.isEmpty ? after : fillTemplate(tpl.after, vals);
    }
    return Card(
      child: Padding(
        padding: const EdgeInsets.all(16),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Wrap(
              spacing: 8,
              crossAxisAlignment: WrapCrossAlignment.center,
              children: [
                Text('So können Sie es beheben',
                    style: theme.textTheme.titleMedium),
                Chip(
                    label:
                        Text(fix.origin == 'ai' ? 'KI-Vorschlag' : 'Vorlage')),
                if (_changed) const Chip(label: Text('angepasst')),
              ],
            ),
            const SizedBox(height: 8),
            Text(text),
            if (fix.whereDe != null && fix.whereDe!.isNotEmpty) ...[
              const SizedBox(height: 4),
              Text(fix.whereDe!, style: theme.textTheme.bodySmall),
            ],
            if (tpl != null && tpl.params.isNotEmpty) ...[
              const SizedBox(height: 16),
              Text('Vorschlag anpassen', style: theme.textTheme.labelLarge),
              const SizedBox(height: 8),
              for (final p in tpl.params) ..._paramField(context, p),
              if (_changed)
                Align(
                  alignment: Alignment.centerLeft,
                  child: TextButton.icon(
                    onPressed: _reset,
                    icon: const Icon(Icons.undo),
                    label: const Text('Zurück zum Vorschlag'),
                  ),
                ),
            ],
            if (code.isNotEmpty) ...[
              const SizedBox(height: 12),
              _CodeBox(code: code),
              const SizedBox(height: 8),
              FilledButton.tonalIcon(
                onPressed: () async {
                  final messenger = ScaffoldMessenger.of(context);
                  await Clipboard.setData(ClipboardData(text: code));
                  messenger
                      .showSnackBar(const SnackBar(content: Text('Kopiert')));
                },
                icon: const Icon(Icons.copy),
                label: Text(
                    _changed ? 'Angepassten Vorschlag kopieren' : 'Kopieren'),
              ),
            ],
            if (after.isNotEmpty && widget.before.isNotEmpty) ...[
              const SizedBox(height: 16),
              Text('Vorher', style: theme.textTheme.labelLarge),
              const SizedBox(height: 4),
              _CodeBox(code: widget.before, marker: '−'),
              const SizedBox(height: 8),
              Text('Nachher', style: theme.textTheme.labelLarge),
              const SizedBox(height: 4),
              _CodeBox(code: after, highlight: true, marker: '+'),
            ],
            if (fix.noteDe != null && fix.noteDe!.isNotEmpty) ...[
              const SizedBox(height: 8),
              Text(fix.noteDe!, style: theme.textTheme.bodySmall),
            ],
          ],
        ),
      ),
    );
  }

  List<Widget> _paramField(BuildContext context, FixParam p) {
    final value = _values[p.name] ?? p.value;
    final check = liveCheck(p, value);
    final Widget field;
    if (p.kind == 'select' && p.options.isNotEmpty) {
      final opts =
          p.options.contains(value) ? p.options : [value, ...p.options];
      field = DropdownButtonFormField<String>(
        initialValue: value,
        decoration: InputDecoration(labelText: p.labelDe),
        items: [
          for (final o in opts) DropdownMenuItem(value: o, child: Text(o))
        ],
        onChanged: (v) => setState(() => _values[p.name] = v ?? p.value),
      );
    } else {
      final color = p.kind == 'color' ? parseColor(value) : null;
      field = TextField(
        controller: _controllers[p.name],
        decoration: InputDecoration(
          labelText: p.labelDe,
          prefixIcon: color == null
              ? null
              : Padding(
                  padding: const EdgeInsets.all(12),
                  child: Container(
                    width: 20,
                    height: 20,
                    decoration: BoxDecoration(
                      color: Color.fromARGB(255, color[0], color[1], color[2]),
                      border: Border.all(),
                    ),
                  ),
                ),
        ),
        onChanged: (v) => setState(() => _values[p.name] = v),
      );
    }
    return [
      field,
      if (check != null)
        Padding(
          padding: const EdgeInsets.only(top: 4, bottom: 8),
          child: Semantics(
            liveRegion: true,
            child: Row(children: [
              Icon(check.ok ? Icons.check_circle : Icons.warning_amber,
                  size: 18,
                  color: check.ok
                      ? Colors.green.shade800
                      : Theme.of(context).colorScheme.error),
              const SizedBox(width: 6),
              Expanded(child: Text(check.messageDe)),
            ]),
          ),
        )
      else
        const SizedBox(height: 8),
    ];
  }
}

class _CodeBox extends StatelessWidget {
  const _CodeBox({required this.code, this.highlight = false, this.marker});

  final String code;
  final bool highlight;

  /// Diff marker shown before the code (FX-1b: not by colour alone); not part of the selectable text.
  final String? marker;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Container(
      width: double.infinity,
      padding: const EdgeInsets.all(12),
      decoration: BoxDecoration(
        color: theme.colorScheme.surfaceContainerHighest,
        border: highlight
            ? Border(
                left: BorderSide(color: theme.colorScheme.primary, width: 4))
            : null,
      ),
      child: Row(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          if (marker != null)
            Padding(
              padding: const EdgeInsets.only(right: 8),
              child: ExcludeSemantics(
                child: Text(marker!,
                    style: const TextStyle(
                        fontFamily: 'monospace', fontWeight: FontWeight.bold)),
              ),
            ),
          Expanded(
            child: SingleChildScrollView(
              scrollDirection: Axis.horizontal,
              child: SelectableText(code,
                  style: const TextStyle(fontFamily: 'monospace')),
            ),
          ),
        ],
      ),
    );
  }
}
