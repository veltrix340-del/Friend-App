import 'package:flutter_test/flutter_test.dart';
import 'package:along_app/core/utils/places.dart';

void main() {
  test('formatRupees formats paise accurately', () {
    expect(formatRupees(60000), '₹600');
    expect(formatRupees(24050), '₹240.50');
  });

  test('findPlace matches preset Kerala towns case-insensitively', () {
    final p = findPlace('cherthala');
    expect(p, isNotNull);
    expect(p!.name, 'Cherthala');
  });
}
