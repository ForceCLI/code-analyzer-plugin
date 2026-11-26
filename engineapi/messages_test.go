package engineapi

import "testing"

var dummyMessageCatalog = MessageCatalog{
	"DummyMessage1": `This has one variable: '%s'`,
	"DummyMessage2": `This has two variables: '%s' and %d`,
}

func panicMessage(f func()) (message string) {
	defer func() {
		if r := recover(); r != nil {
			message = JSString(r)
		}
	}()
	f()
	return ""
}

func TestMessageCatalog(t *testing.T) {
	t.Run("When arguments are correctly passed in then it they get filled as they should", func(t *testing.T) {
		assertEqual(t, MessageFromCatalog(dummyMessageCatalog, "DummyMessage1", "abc"), `This has one variable: 'abc'`)
		assertEqual(t, MessageFromCatalog(dummyMessageCatalog, "DummyMessage2", "abc", 3), `This has two variables: 'abc' and 3`)
	})
	t.Run("When too few variables are passed in then throw error", func(t *testing.T) {
		assertEqual(t, panicMessage(func() { MessageFromCatalog(dummyMessageCatalog, "DummyMessage1") }),
			"Incorrect number of variables supplied to the message 'DummyMessage1' in the message catalog.\nExpected amount: 1. Actual amount: 0.")
	})
	t.Run("When too many variables are passed in then throw error", func(t *testing.T) {
		assertEqual(t, panicMessage(func() { MessageFromCatalog(dummyMessageCatalog, "DummyMessage1", "low", 2) }),
			"Incorrect number of variables supplied to the message 'DummyMessage1' in the message catalog.\nExpected amount: 1. Actual amount: 2.")
	})
	t.Run("When message id does not exist in the catalog then throw error", func(t *testing.T) {
		assertEqual(t, panicMessage(func() { MessageFromCatalog(dummyMessageCatalog, "doesNotExist") }),
			`Message with id "doesNotExist" does not exist in the message catalog.`)
	})
}
