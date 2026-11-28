import 'dart:convert';
import 'dart:io';

import 'package:compliance_checker/fix_template.dart';
import 'package:flutter_test/flutter_test.dart';

void main() {
  // Spec: FX-2b — the shared table: the app fills exactly like backend/internal/fixes.
  test('fill parity with Go', () {
    final j = jsonDecode(File('../testdata/fill-cases.json').readAsStringSync())
        as Map<String, dynamic>;
    for (final c in j['fill'] as List) {
      final m = c as Map<String, dynamic>;
      final vals = (m['values'] as Map).cast<String, String>();
      expect(fillTemplate(m['template'] as String, vals), m['want'],
          reason: m['template'] as String);
    }
    for (final c in j['ratio'] as List) {
      final m = c as Map<String, dynamic>;
      final r = contrastOf(m['fg'] as String, m['bg'] as String);
      expect(r, isNotNull, reason: '${m['fg']}');
      expect(ratioDe(r!), m['want'], reason: '${m['fg']} on ${m['bg']}');
    }
  });

  // Spec: FX-2c — deterministic live checks.
  test('live checks', () {
    const contrast = FixParam(
        name: 'suggestedFg',
        kind: 'color',
        labelDe: 'Textfarbe',
        value: '#595959',
        check: 'contrast',
        context: {'bg': '#ffffff', 'min': '4.5'});
    expect(liveCheck(contrast, '#595959')!.ok, isTrue);
    expect(liveCheck(contrast, '#777777')!.messageDe, contains('reicht nicht'));
    expect(liveCheck(contrast, 'blau')!.ok, isFalse);
    const alt = FixParam(
        name: 'alt', kind: 'text', labelDe: 'a', value: '', check: 'alt');
    expect(liveCheck(alt, 'IMG_1234.jpg')!.messageDe, contains('Dateiname'));
    expect(liveCheck(alt, 'DSC 0042')!.ok, isFalse);
    expect(liveCheck(alt, '')!.ok, isFalse);
    expect(liveCheck(alt, 'Grüntee Sencha, 100 g')!.ok, isTrue);
    const label = FixParam(
        name: 'l', kind: 'text', labelDe: 'l', value: '', check: 'label');
    expect(liveCheck(label, '  ')!.ok, isFalse);
    const lang = FixParam(
        name: 'lang', kind: 'select', labelDe: 'l', value: 'de', check: 'lang');
    expect(liveCheck(lang, 'de-AT')!.ok, isTrue);
    expect(liveCheck(lang, 'deutsch')!.ok, isFalse);
  });
}
