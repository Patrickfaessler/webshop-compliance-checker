import 'dart:convert';

import 'package:compliance_checker/api/api_client.dart';
import 'package:compliance_checker/screens/result_page.dart'
    show AiBlock, ResultPage;
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

import 'fake_api.dart';
import 'screens_test.dart' show openApp;

http.Response _json(Object body, [int code = 200]) =>
    http.Response.bytes(utf8.encode(jsonEncode(body)), code,
        headers: {'content-type': 'application/json; charset=utf-8'});

const _aiJson = {
  'status': 'done',
  'disclaimerDe': 'KI-Hinweis – kann falsch sein, bitte selbst prüfen.',
  'hints': [
    {
      'check': 'AI-A2',
      'checkNameDe': 'Bildtexte (zu A2)',
      'url': 'https://shop.at/',
      'text': 'Bild',
      'verdict': 'mismatch',
      'verdictDe': 'passt nicht',
      'quote': 'Bild',
      'reasonDe': 'Sagt nicht, was zu sehen ist.',
      'suggestionDe': 'Kaffeemühle aus Holz',
    },
    {
      'check': 'AI-A2',
      'checkNameDe': 'Bildtexte (zu A2)',
      'url': 'https://shop.at/',
      'text': 'Rote Mühle',
      'verdict': 'ok',
      'verdictDe': 'passt',
      'quote': 'Rote Mühle',
      'reasonDe': 'Passt.',
    },
    {
      'check': 'AI-R1',
      'checkNameDe': 'Impressum inhaltlich (zu R1)',
      'url': 'https://shop.at/impressum',
      'verdict': 'doubtful',
      'verdictDe': 'fraglich',
      'quote': 'Muster GmbH',
      'reasonDe': 'Registernummer fehlt.',
      'missingDe': ['Firmenbuch-/Registernummer'],
    },
  ],
  'checks': [
    {'check': 'AI-A2', 'checkNameDe': 'Bildtexte (zu A2)', 'checked': 20, 'beyond': 10},
    {'check': 'AI-A3', 'checkNameDe': 'Beschriftungen von Formularfeldern (zu A3)'},
    {'check': 'AI-R1', 'checkNameDe': 'Impressum inhaltlich (zu R1)', 'checked': 1},
  ],
};

void main() {
  // Spec: AI-4a, AI-4b — config endpoint and the switch in the request.
  test('aiAvailable reads /api/config, false on error; switch is sent',
      () async {
    final requests = <http.Request>[];
    final api = HttpApiClient(
        baseUrl: 'http://api.test',
        client: MockClient((r) async {
          requests.add(r);
          if (r.url.path == '/api/config') return _json({'aiAssistant': true});
          return _json({'id': 'a', 'status': 'queued', 'aiAssistant': true}, 202);
        }));
    expect(await api.aiAvailable(), isTrue);
    final s = await api.createScan('https://shop.at', ['legal'], aiAssistant: true);
    expect(jsonDecode(requests.last.body)['aiAssistant'], true);
    expect(s.aiAssistant, isTrue);

    final broken = HttpApiClient(
        baseUrl: 'http://api.test',
        client: MockClient((r) async => http.Response('x', 500)));
    expect(await broken.aiAvailable(), isFalse);
  });

  // Spec: AI-3b, AI-2 — hints parse with German labels.
  test('AiReport parses hints and check lines', () {
    final r = AiReport.fromJson(_aiJson);
    expect(r.hints, hasLength(3));
    expect(r.hints.first.suggestionDe, 'Kaffeemühle aus Holz');
    expect(r.hints.last.missingDe, ['Firmenbuch-/Registernummer']);
    expect(r.checks.first.linesDe, '20 geprüft · 10 weitere nicht geprüft');
    expect(ScanStatus.fromJson({'id': 'x', 'status': 'done'}).ai, isNull);
  });

  // Spec: AI-4a, AI-4b — switch only with a key, off by default, sent when ticked.
  testWidgets('start page offers the AI switch only when available',
      (tester) async {
    final api = FakeApi(ai: true, statuses: [statusOf('new123', 'queued')]);
    await openApp(tester, api);
    final label = find.text('KI-Assistent (zusätzliche Hinweise, dauert länger)');
    expect(label, findsOneWidget);
    await tester.enterText(find.byType(TextField).first, 'shop.at');
    await tester.tap(label);
    await tester.tap(find.text('Jetzt prüfen'));
    await tester.pump();
    expect(api.createdAiAssistant, isTrue);
  });

  // Spec: AI-4b
  testWidgets('no AI switch without a key on the server', (tester) async {
    await openApp(tester, FakeApi());
    expect(find.textContaining('KI-Assistent'), findsNothing);
  });

  // Spec: AI-3b, AI-3c — own block with disclaimer; "passt" only counted; empty checks hidden.
  testWidgets('AI block shows hints with quote', (tester) async {
    await tester.pumpWidget(MaterialApp(
        home: Scaffold(
            body: SingleChildScrollView(
                child: AiBlock(report: AiReport.fromJson(_aiJson))))));
    expect(find.text('KI-Hinweise'), findsOneWidget);
    expect(find.text('KI-Hinweis – kann falsch sein, bitte selbst prüfen.'),
        findsOneWidget);
    expect(find.text('20 geprüft · 10 weitere nicht geprüft · 1 passen'),
        findsOneWidget);
    expect(find.text('passt nicht: „Bild“'), findsOneWidget);
    expect(find.text('Vorschlag: „Kaffeemühle aus Holz“'), findsOneWidget);
    expect(find.text('Fehlt: Firmenbuch-/Registernummer'), findsOneWidget);
    expect(find.textContaining('Rote Mühle'), findsNothing);
    expect(find.textContaining('Beschriftungen von Formularfeldern'), findsNothing);
  });

  // Spec: AI-4c — the finished result shows at once; polling goes on until the hints are there.
  testWidgets('result page keeps polling while the AI runs', (tester) async {
    final running = AiReport.fromJson(const {
      'status': 'running',
      'noteDe': 'KI-Hinweise werden erstellt …',
      'disclaimerDe': 'KI-Hinweis – kann falsch sein, bitte selbst prüfen.',
    });
    final api = FakeApi(statuses: [
      statusOf('new123', 'done', score: 80, ai: running),
      statusOf('new123', 'done', score: 80, ai: AiReport.fromJson(_aiJson)),
    ]);
    tester.view.physicalSize = const Size(900, 3000);
    tester.view.devicePixelRatio = 1;
    addTearDown(tester.view.reset);
    await tester.pumpWidget(MaterialApp(
        home: ResultPage(
            api: api,
            scanId: 'new123',
            pollInterval: const Duration(seconds: 2))));
    await tester.pump();
    await tester.pump();
    expect(find.text('KI-Hinweise werden erstellt …'), findsOneWidget);
    await tester.pump(const Duration(seconds: 3));
    await tester.pump();
    expect(api.getCalls, greaterThanOrEqualTo(2));
    expect(find.text('passt nicht: „Bild“'), findsOneWidget);
    final calls = api.getCalls;
    await tester.pump(const Duration(seconds: 10));
    expect(api.getCalls, calls, reason: 'polling stops once the hints are there');
  });
}
