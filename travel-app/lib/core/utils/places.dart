import 'package:intl/intl.dart';

class PlacePoint {
  final String name;
  final double lat;
  final double lng;

  const PlacePoint(this.name, this.lat, this.lng);

  Map<String, dynamic> toJson() => {'name': name, 'lat': lat, 'lng': lng};
}

const presetPlaces = <PlacePoint>[
  PlacePoint('Alappuzha', 9.4981, 76.3388),
  PlacePoint('Cherthala', 9.6838, 76.3364),
  PlacePoint('Aroor', 9.8768, 76.3061),
  PlacePoint('Vyttila', 9.9683, 76.3182),
  PlacePoint('Kochi', 9.9312, 76.2673),
  PlacePoint('Ernakulam', 9.9816, 76.2999),
  PlacePoint('Kottayam', 9.5916, 76.5222),
  PlacePoint('Thrissur', 10.5276, 76.2144),
  PlacePoint('Kollam', 8.8932, 76.6141),
  PlacePoint('Thiruvananthapuram', 8.5241, 76.9366),
];

PlacePoint? findPlace(String name) {
  final target = name.trim().toLowerCase();
  for (final p in presetPlaces) {
    if (p.name.toLowerCase() == target) return p;
  }
  return null;
}

String formatRupees(int paise) {
  final amount = paise / 100.0;
  final fmt = NumberFormat.currency(
    locale: 'en_IN',
    symbol: '₹',
    decimalDigits: paise % 100 == 0 ? 0 : 2,
  );
  return fmt.format(amount);
}

String formatDateTime(String iso) {
  final dt = DateTime.tryParse(iso)?.toLocal();
  if (dt == null) return iso;
  return DateFormat('EEE, d MMM · h:mm a').format(dt);
}

String preferenceLabel(String pref) {
  switch (pref) {
    case 'company':
      return 'Company wanted';
    case 'expense_sharing':
      return 'Expense sharing';
    default:
      return 'Company & split';
  }
}

String vehicleLabel(String type) {
  switch (type) {
    case 'motorcycle':
      return 'Bike';
    case 'scooter':
      return 'Scooter';
    default:
      return 'Car';
  }
}

