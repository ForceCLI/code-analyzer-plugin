public with sharing class Shapes {
	public virtual class Shape {
		public virtual List<Account> load() {
			return null;
		}
	}
	public class Square extends Shape {
		public override List<Account> load() {
			return [SELECT Name FROM Account];
		}
	}
	public static Shape square() {
		return new Square();
	}
}
