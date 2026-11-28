import 'dart:math' as math;

/// Fix templates in the app (specs/12-fix-workflow.md FX-2). Must give the same output as the Go
/// package backend/internal/fixes (Fill, Values, RatioDe); the shared table testdata/fill-cases.json
/// is run by both test suites (FX-2b).

/// HTML-escapes like Go's html.EscapeString.
String escapeAttr(String s) => s
    .replaceAll('&', '&amp;')
    .replaceAll("'", '&#39;')
    .replaceAll('<', '&lt;')
    .replaceAll('>', '&gt;')
    .replaceAll('"', '&#34;');

final _placeholder = RegExp(r'\{\{(\w+)\}\}');

/// Replaces every {{name}} with the escaped value; unknown names stay. Values are not filled again.
String fillTemplate(String tmpl, Map<String, String> values) =>
    tmpl.replaceAllMapped(_placeholder, (m) {
      final v = values[m.group(1)];
      return v == null ? m.group(0)! : escapeAttr(v);
    });

/// Parses #rgb, #rrggbb, rgb(…) and opaque rgba(…); null otherwise.
List<int>? parseColor(String input) {
  final s = input.trim().toLowerCase();
  if (s.startsWith('#')) {
    var h = s.substring(1);
    if (h.length == 3) h = h.split('').map((c) => '$c$c').join();
    if (h.length != 6 || !RegExp(r'^[0-9a-f]{6}$').hasMatch(h)) return null;
    final v = int.parse(h, radix: 16);
    return [(v >> 16) & 255, (v >> 8) & 255, v & 255];
  }
  String inner;
  if (s.startsWith('rgba(') && s.endsWith(')')) {
    inner = s.substring(5, s.length - 1);
  } else if (s.startsWith('rgb(') && s.endsWith(')')) {
    inner = s.substring(4, s.length - 1);
  } else {
    return null;
  }
  final parts = inner.split(',');
  if (parts.length != 3 && parts.length != 4) return null;
  if (parts.length == 4) {
    final a = double.tryParse(parts[3].trim());
    if (a == null || a < 1) return null;
  }
  final out = <int>[];
  for (var i = 0; i < 3; i++) {
    final v = int.tryParse(parts[i].trim());
    if (v == null || v < 0 || v > 255) return null;
    out.add(v);
  }
  return out;
}

double _luminance(List<int> c) {
  double ch(int v) {
    final x = v / 255;
    return x <= 0.03928
        ? x / 12.92
        : math.pow((x + 0.055) / 1.055, 2.4).toDouble();
  }

  return 0.2126 * ch(c[0]) + 0.7152 * ch(c[1]) + 0.0722 * ch(c[2]);
}

/// WCAG contrast of two CSS colours; null if one is not an opaque colour.
double? contrastOf(String fg, String bg) {
  final a = parseColor(fg), b = parseColor(bg);
  if (a == null || b == null) return null;
  var la = _luminance(a), lb = _luminance(b);
  if (la < lb) {
    final t = la;
    la = lb;
    lb = t;
  }
  return (la + 0.05) / (lb + 0.05);
}

/// One decimal, rounded down, German comma (like fixes.RatioDe).
String ratioDe(double r) =>
    ((r * 10).floor() / 10).toStringAsFixed(1).replaceAll('.', ',');

/// One adjustable value of a fix (FX-2a).
class FixParam {
  const FixParam(
      {required this.name,
      required this.kind,
      required this.labelDe,
      required this.value,
      this.options = const [],
      this.check,
      this.context = const {}});

  final String name;
  final String kind; // text | color | select
  final String labelDe;
  final String value;
  final List<String> options;
  final String? check; // contrast | alt | label | lang
  final Map<String, String> context;

  factory FixParam.fromJson(Map<String, dynamic> j) => FixParam(
        name: j['name'] as String,
        kind: (j['kind'] as String?) ?? 'text',
        labelDe: (j['labelDe'] as String?) ?? '',
        value: (j['value'] as String?) ?? '',
        options: [
          for (final o in (j['options'] as List? ?? const [])) o as String
        ],
        check: j['check'] as String?,
        context: {
          for (final e in ((j['context'] as Map?) ?? const {}).entries)
            e.key as String: e.value as String
        },
      );
}

/// The unfilled fix (FX-2a).
class FixTemplate {
  const FixTemplate(
      {required this.textDe,
      required this.code,
      this.after = '',
      this.params = const []});

  final String textDe;
  final String code;
  final String after;
  final List<FixParam> params;

  factory FixTemplate.fromJson(Map<String, dynamic> j) => FixTemplate(
        textDe: (j['textDe'] as String?) ?? '',
        code: (j['code'] as String?) ?? '',
        after: (j['after'] as String?) ?? '',
        params: [
          for (final p in (j['params'] as List? ?? const []))
            FixParam.fromJson(p as Map<String, dynamic>)
        ],
      );

  /// Placeholder values: the current values plus derived ones (like fixes.Values).
  Map<String, String> valuesFor(Map<String, String> current) {
    final vals = <String, String>{};
    for (final p in params) {
      final v = current[p.name] ?? p.value;
      vals[p.name] = v;
      if (p.check == 'contrast') {
        final r = contrastOf(v, p.context['bg'] ?? '');
        if (r != null) vals['ratio'] = ratioDe(r);
      }
    }
    return vals;
  }
}

/// Result of a live check (FX-2c): ok or a German warning.
class LiveCheck {
  const LiveCheck(this.ok, this.messageDe);
  final bool ok;
  final String messageDe;
}

final _fileNameAlt = RegExp(
    r'^[\w\-. ()]*\.(jpe?g|png|gif|webp|svg|avif|bmp|tiff?)$',
    caseSensitive: false);
final _cameraAlt = RegExp(
    r'^(img|dsc|dscn|image|photo|pic|bild|foto)[_\- ]?\d+$',
    caseSensitive: false);

/// Deterministic checks of an adjusted value (FX-2c); null when the parameter has none.
LiveCheck? liveCheck(FixParam p, String value) {
  final v = value.trim();
  switch (p.check) {
    case 'contrast':
      final r = contrastOf(v, p.context['bg'] ?? '');
      if (r == null) {
        return const LiveCheck(false, 'Keine gültige Farbe (z. B. #595959).');
      }
      final min = double.tryParse(p.context['min'] ?? '') ?? 4.5;
      final minDe = min.toString().replaceAll('.', ',');
      // compare the shown (rounded down) value, so "4,4:1 reicht" can never appear
      final shown = (r * 10).floor() / 10;
      return shown >= min
          ? LiveCheck(
              true, 'Kontrast ${ratioDe(r)}:1 – reicht (mind. $minDe:1).')
          : LiveCheck(false,
              'Kontrast ${ratioDe(r)}:1 – reicht nicht (mind. $minDe:1).');
    case 'alt':
      if (v.isEmpty) {
        return const LiveCheck(false,
            'Leerer Text: nur für rein dekorative Bilder richtig. Inhaltliche Bilder brauchen eine Beschreibung.');
      }
      if (_fileNameAlt.hasMatch(v) || _cameraAlt.hasMatch(v)) {
        return const LiveCheck(false,
            'Das sieht wie ein Dateiname aus. Beschreiben Sie, was das Bild zeigt.');
      }
      return const LiveCheck(true, 'Beschreibung vorhanden.');
    case 'label':
      return v.isEmpty
          ? const LiveCheck(false, 'Die Beschriftung darf nicht leer sein.')
          : const LiveCheck(true, 'Beschriftung vorhanden.');
    case 'lang':
      return RegExp(r'^[a-zA-Z]{2,3}(-[a-zA-Z0-9]{1,8})*$').hasMatch(v)
          ? const LiveCheck(true, 'Gültiger Sprachcode.')
          : const LiveCheck(
              false, 'Kein gültiger Sprachcode (z. B. de oder de-AT).');
  }
  return null;
}
