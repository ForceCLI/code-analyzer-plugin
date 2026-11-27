/* global moment */
/* exported sharedHelper */
({
    doInit: function (component, event, helper) {
        var action = component.get('c.getItems');
        action.setCallback(this, function (response) {
            var state = response.getState();
            if (state === 'SUCCESS') {
                component.set('v.items', response.getReturnValue());
                implicitOne = state;
            } else {
                $A.log('error', response.getError());
            }
        });
        $A.enqueueAction(action);
        helper.format(moment(), $Label.c.Title, $Locale.timezone);
    },
    handleChange: function (cmp, evt) {
        var value = evt.getParam('value');
        for (implicitLoop in value) {}
        for (var i = 0; i < value.length; i++) { cmp.set('v.index', i); }
        [implicitA, implicitB] = [1, 2];
        sharedHelper(value);
        require('fs');
        module.exports = value;
        return arguments.length;
    }
});
function sharedHelper(x) { return x; }
var topLevel = 1;
