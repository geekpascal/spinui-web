// HYPERHAT-PROTECTED-VERIFIER-v2
const assert = require('assert');
const {validate,update}=require('./form');assert.equal(validate({name:'',email:'bad'}).ok,false);let v=validate({name:'Ada',email:'ada@example.com'});assert(v.ok);let x=update({id:1,name:'Ada',role:'admin'},{name:'Grace'});assert.deepEqual(x,{id:1,name:'Grace',role:'admin'});
console.log('All verifier checks passed');
