trigger TextBlock on Account (before insert) {
    String s = '''
one 'two' three
''';
    String t = '''
one 'two' three
''';
}
